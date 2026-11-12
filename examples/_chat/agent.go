package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"slices"
	"strings"
	"time"

	"cloud.google.com/go/bigquery"
	"google.golang.org/api/iterator"
	"google.golang.org/genai"
)

const (
	maxSteps       = 40        // model calls in one answer
	maxResult      = 48 << 10  // bytes of one tool result
	maxRows        = 200       // rows bq_query returns
	maxBytesBilled = 10 << 30  // bytes one query may scan
	maxMatches     = 50        // lines search_files returns
)

const systemPrompt = `You are a data analyst in a chat. The markdown files describe the data: start with list_files and AGENTS.md then read what you need before you query.
You may query only the tables that bq_schema lists; a query that reads any other table is refused. Use bq_schema to check tables and columns, and bq_query to run one read-only SELECT at a time. The user sees the cost of each query and accepts or rejects it before it runs, so do not ask for permission yourself. Keep results small: aggregate and LIMIT in SQL.
When numbers are easier to see than to read, call render_chart; it shows the chart to the user right away, below what you have written so far. Use type "table" for a grid.
Answer in short plain text without markdown, since the chat does not render it. Say which table the numbers came from.`

// emptyReplyNote asks the model for its answer after a reply without one.
const emptyReplyNote = "Your last reply was empty. Answer the question now from what you have found."

// maxEmptyReplies is how many such replies in a row an answer asks again after.
const maxEmptyReplies = 2

var chartTypes = []string{"area", "bar", "bubble", "calendar", "candlestick", "column", "combo", "gauge", "geo", "histogram", "line", "pie", "sankey", "scatter", "stepped-area", "table", "timeline", "treemap"}

type agent struct {
	client *genai.Client
	model  string
	docs   fs.FS // markdown only
	bq     *bigquery.Client

	schemas *cache[string, any] // results of bq_schema, by dataset and table

	project string     // where a dataset without a project is looked up
	allowed *allowList // the only tables the agent may query or describe
}

// allowedTablesFile, in the docs directory, lists the tables the agent may
// query: one project.dataset.table per line, with # for comments.
const allowedTablesFile = "allowed-tables.txt"

type allowList struct {
	names []string // in the file's order
	set   map[string]bool
}

func loadAllowList(fsys fs.FS, name string) (*allowList, error) {
	b, err := fs.ReadFile(fsys, name)
	if err != nil {
		return nil, err
	}
	l := &allowList{set: map[string]bool{}}
	for i, line := range strings.Split(string(b), "\n") {
		line = strings.ReplaceAll(strings.TrimSpace(line), "`", "")
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.Count(line, ".") != 2 || strings.ContainsAny(line, " \t") {
			return nil, fmt.Errorf("%s:%d: %q is not project.dataset.table", name, i+1, line)
		}
		if !l.set[line] {
			l.set[line] = true
			l.names = append(l.names, line)
		}
	}
	if len(l.names) == 0 {
		return nil, fmt.Errorf("%s lists no tables", name)
	}
	return l, nil
}

// check refuses a query unless every table it reads is on the list. The
// tables come from BigQuery's dry run, not from the SQL's text, so aliases,
// subqueries and quoting cannot hide one.
func (l *allowList) check(sql string, referenced []*bigquery.Table) error {
	upper := strings.ToUpper(sql)
	if strings.Contains(upper, "INFORMATION_SCHEMA") || strings.Contains(upper, "EXTERNAL_QUERY") {
		return errors.New("INFORMATION_SCHEMA and EXTERNAL_QUERY are not allowed; use bq_schema to see tables and columns")
	}
	if len(referenced) >= 50 {
		return errors.New("the query reads too many tables to check against the allowed list")
	}
	var denied []string
	for _, t := range referenced {
		if name := t.ProjectID + "." + t.DatasetID + "." + t.TableID; !l.set[name] {
			denied = append(denied, name)
		}
	}
	if len(denied) > 0 {
		return fmt.Errorf("the query reads tables that are not on the allowed list: %s; call bq_schema to see the allowed tables", strings.Join(denied, ", "))
	}
	return nil
}

func str(desc string) map[string]any { return map[string]any{"type": "string", "description": desc} }

func def(name, desc string, props map[string]any, required ...string) *genai.FunctionDeclaration {
	schema := map[string]any{"type": "object", "properties": props}
	if len(required) > 0 {
		schema["required"] = required
	}
	return &genai.FunctionDeclaration{Name: name, Description: desc, ParametersJsonSchema: schema}
}

var toolDefs = []*genai.FunctionDeclaration{
	def("list_files", "Lists the paths of all files. Only markdown files (.md) can be read or searched; the other paths show what else exists.", map[string]any{}),
	def("read_file", "Returns the text of one markdown file.", map[string]any{"path": str("a path from list_files")}, "path"),
	def("search_files", "Finds a word or phrase in the markdown files, ignoring case. Returns each match's path, line number and line.", map[string]any{"query": str("the text to look for")}, "query"),
	def("bq_schema", "Describes the tables you may query. Without arguments it lists their datasets; with a dataset it lists the allowed tables in it; with a dataset and a table it lists columns.", map[string]any{
		"dataset": str("a dataset as bq_schema lists it: project.dataset"),
		"table":   str("a table id in the dataset"),
	}),
	def("bq_query", fmt.Sprintf("Runs one read-only GoogleSQL SELECT and returns its columns and at most %d rows.", maxRows), map[string]any{"sql": str("the SELECT statement")}, "sql"),
	def("render_chart", "Shows a chart or a table in the chat.", map[string]any{
		"type":  map[string]any{"type": "string", "enum": chartTypes},
		"title": str("a short title"),
		"data": map[string]any{"type": "array", "items": map[string]any{"type": "array"},
			"description": "rows; the first row holds the column labels, the first column the categories"},
		"options": map[string]any{"type": "object", "description": "optional Google Charts options"},
	}, "type", "data"),
}

// candidateModels are tried in order when no model is named: the most
// advanced first, down to one that is generally available.
var candidateModels = []string{"gemini-3.1-pro-preview", "gemini-3-pro-preview", "gemini-2.5-pro"}

// pickModel returns the first of the models that answers a one-word request
// in this project and location, which proves both that the model exists and
// that the project may call it.
func pickModel(ctx context.Context, client *genai.Client, models []string) (string, error) {
	var errs []error
	for _, m := range models {
		start := time.Now()
		_, err := client.Models.GenerateContent(ctx, m, genai.Text("ping"), nil)
		if err == nil {
			log.Printf("model %s: ok in %s", m, time.Since(start).Round(time.Millisecond))
			return m, nil
		}
		log.Printf("model %s: %v", m, err)
		errs = append(errs, fmt.Errorf("%s: %w", m, err))
	}
	return "", fmt.Errorf("no usable model: %w", errors.Join(errs...))
}

// emitFunc adds one part to the answer on the page.
type emitFunc func(Part)

// confirmFunc asks the user to accept a query that scans the given bytes.
type confirmFunc func(ctx context.Context, sql string, bytes int64) (bool, error)

// answer runs the tool loop for the last message in history, emitting text,
// tool calls and charts as they come, and returns the history with the
// answer in it. id marks the turn's log lines.
func (a *agent) answer(ctx context.Context, id string, history []*genai.Content, emit emitFunc, confirm confirmFunc) ([]*genai.Content, error) {
	config := &genai.GenerateContentConfig{
		SystemInstruction: &genai.Content{Parts: []*genai.Part{{Text: systemPrompt}}},
		Tools:             []*genai.Tool{{FunctionDeclarations: toolDefs}},
	}
	empties := 0
	for step := 1; step <= maxSteps; step++ {
		if step == maxSteps {
			// Out of steps: the model answers from what it has, without tools.
			log.Printf("[%s] step %d: last step, tools are off", id, step)
			last := *config
			last.ToolConfig = &genai.ToolConfig{FunctionCallingConfig: &genai.FunctionCallingConfig{Mode: genai.FunctionCallingConfigModeNone}}
			config = &last
			// The note joins the tool results in the last message, so that
			// the results still come right after their calls.
			if n := len(history); n > 0 && history[n-1].Role == genai.RoleUser {
				history[n-1].Parts = append(history[n-1].Parts, genai.NewPartFromText("You have used all your tool calls for this question. Answer now from what you have found, and say what is missing."))
			}
		}
		start := time.Now()
		log.Printf("[%s] step %d: calling %s with %d messages", id, step, a.model, len(history))
		resp, err := a.client.Models.GenerateContent(ctx, a.model, history, config)
		took := time.Since(start).Round(time.Millisecond)
		if err != nil {
			log.Printf("[%s] step %d: model error after %s (context: %v): %v", id, step, took, ctx.Err(), err)
			return nil, fmt.Errorf("model: %w", err)
		}
		if u := resp.UsageMetadata; u != nil {
			log.Printf("[%s] step %d: model replied in %s; tokens: prompt %d, cached %d, thoughts %d, output %d", id, step, took,
				u.PromptTokenCount, u.CachedContentTokenCount, u.ThoughtsTokenCount, u.CandidatesTokenCount)
		}
		if len(resp.Candidates) == 0 || resp.Candidates[0].Content == nil {
			if f := resp.PromptFeedback; f != nil {
				log.Printf("[%s] step %d: prompt blocked: %s %s", id, step, f.BlockReason, f.BlockReasonMessage)
			}
			for _, cand := range resp.Candidates {
				log.Printf("[%s] step %d: empty candidate: finish %s %s", id, step, cand.FinishReason, cand.FinishMessage)
			}
			return nil, errors.New("the model returned no answer")
		}
		// The content goes back whole: its parts carry the thought
		// signatures the model wants returned with its function calls.
		content := resp.Candidates[0].Content
		log.Printf("[%s] step %d: finish %s, %d parts", id, step, resp.Candidates[0].FinishReason, len(content.Parts))
		if !hasAnswer(content) {
			// Gemini sometimes ends a turn with a part of empty text. The reply
			// stays out of the history, where its part without data would get
			// the next request refused, and the model is asked again.
			if empties++; empties > maxEmptyReplies {
				return nil, errors.New("the model returned an empty answer; ask again")
			}
			log.Printf("[%s] step %d: the reply was empty; asking for the answer (%d of %d)", id, step, empties, maxEmptyReplies)
			if n := len(history); empties == 1 && n > 0 && history[n-1].Role == genai.RoleUser {
				history[n-1].Parts = append(history[n-1].Parts, genai.NewPartFromText(emptyReplyNote))
			}
			continue
		}
		empties = 0
		history = append(history, content)
		var results []*genai.Part
		for _, p := range content.Parts {
			switch {
			case p.FunctionCall != nil:
				call := p.FunctionCall
				input, err := json.Marshal(call.Args)
				if err != nil {
					return nil, err
				}
				if call.Name != "render_chart" {
					emit(toolPart(call.Name, call.Args))
				}
				log.Printf("[%s] step %d: tool %s %s", id, step, call.Name, capped(string(input), 2000))
				toolStart := time.Now()
				body, failed := a.call(ctx, id, call.Name, input, emit, confirm)
				toolTook := time.Since(toolStart).Round(time.Millisecond)
				key := "result"
				if failed {
					key = "error"
					log.Printf("[%s] step %d: tool %s failed in %s: %s", id, step, call.Name, toolTook, capped(body, 2000))
				} else {
					log.Printf("[%s] step %d: tool %s ok in %s, %d bytes: %s", id, step, call.Name, toolTook, len(body), capped(body, 300))
				}
				result := genai.NewPartFromFunctionResponse(call.Name, map[string]any{key: body})
				result.FunctionResponse.ID = call.ID
				results = append(results, result)
			case p.Thought:
				log.Printf("[%s] step %d: thought: %s", id, step, capped(p.Text, 500))
			case strings.TrimSpace(p.Text) != "":
				log.Printf("[%s] step %d: text: %s", id, step, capped(p.Text, 500))
				emit(Part{Kind: "text", Text: strings.TrimSpace(p.Text)})
			}
		}
		if len(results) == 0 {
			return history, nil
		}
		history = append(history, &genai.Content{Role: genai.RoleUser, Parts: results})
	}
	return nil, errors.New("the answer needed too many steps")
}

// hasAnswer reports whether the model's reply calls a tool or says
// something to the user. Thoughts alone are not an answer.
func hasAnswer(c *genai.Content) bool {
	for _, p := range c.Parts {
		if p.FunctionCall != nil || (!p.Thought && strings.TrimSpace(p.Text) != "") {
			return true
		}
	}
	return false
}

// toolPart describes a tool call for the page in plain words: a label, what
// the call worked on, and for a query its SQL.
func toolPart(name string, args map[string]any) Part {
	arg := func(key string) string {
		s, _ := args[key].(string)
		return s
	}
	p := Part{Kind: "tool"}
	switch name {
	case "list_files":
		p.Text = "Listed files"
	case "read_file":
		p.Text, p.Detail = "Read", arg("path")
	case "search_files":
		p.Text, p.Detail = "Searched the docs for", arg("query")
	case "bq_schema":
		switch {
		case arg("dataset") == "":
			p.Text = "Listed datasets"
		case arg("table") == "":
			p.Text, p.Detail = "Listed tables in", arg("dataset")
		default:
			p.Text, p.Detail = "Checked columns of", arg("dataset")+"."+arg("table")
		}
	case "bq_query":
		p.Text, p.Code = "Query", arg("sql")
	default:
		input, _ := json.Marshal(args)
		p.Text, p.Detail = name, capped(string(input), 300)
	}
	return p
}

// call runs one tool and returns its result as text, and whether it failed.
// A failure goes back to the model, which can correct itself.
func (a *agent) call(ctx context.Context, id, name string, input []byte, emit emitFunc, confirm confirmFunc) (string, bool) {
	var args struct {
		Path, Query, Dataset, Table, SQL, Type, Title string
		Data                                          [][]any
		Options                                       map[string]any
	}
	if err := json.Unmarshal(input, &args); err != nil {
		return "bad arguments: " + err.Error(), true
	}
	var res any
	var err error
	switch name {
	case "list_files":
		res, err = a.listFiles()
	case "read_file":
		var b []byte
		b, err = fs.ReadFile(a.docs, args.Path)
		res = string(b)
	case "search_files":
		res, err = a.searchFiles(args.Query)
	case "bq_schema":
		res, err = a.schema(ctx, args.Dataset, args.Table)
	case "bq_query":
		res, err = a.query(ctx, id, args.SQL, confirm)
	case "render_chart":
		res, err = renderChart(emit, args.Type, args.Title, args.Data, args.Options)
	default:
		err = fmt.Errorf("no tool %q", name)
	}
	if err != nil {
		return err.Error(), true
	}
	if s, ok := res.(string); ok {
		return capped(s, maxResult), false
	}
	b, err := json.Marshal(res)
	if err != nil {
		return err.Error(), true
	}
	return capped(string(b), maxResult), false
}

func capped(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return strings.ToValidUTF8(s[:n], "") + "… [truncated]"
}

// mdFS lists every file of a file system, except hidden ones, and opens only
// its markdown files. Every tool that reads files goes through it.
type mdFS struct{ fs.FS }

func isMarkdown(name string) bool { return strings.HasSuffix(strings.ToLower(name), ".md") }

func (m mdFS) Open(name string) (fs.File, error) {
	f, err := m.FS.Open(name)
	if err != nil {
		return nil, err
	}
	if st, err := f.Stat(); err != nil || (!st.IsDir() && !isMarkdown(name)) {
		f.Close()
		return nil, &fs.PathError{Op: "open", Path: name, Err: errNotMarkdown}
	}
	return f, nil
}

var errNotMarkdown = errors.New("only markdown files (.md) can be read")

func (m mdFS) ReadDir(name string) ([]fs.DirEntry, error) {
	entries, err := fs.ReadDir(m.FS, name)
	return slices.DeleteFunc(entries, func(e fs.DirEntry) bool {
		return strings.HasPrefix(e.Name(), ".")
	}), err
}

func (a *agent) listFiles() ([]string, error) {
	var paths []string
	err := fs.WalkDir(a.docs, ".", func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			paths = append(paths, p)
		}
		return err
	})
	return paths, err
}

func (a *agent) searchFiles(query string) ([]map[string]any, error) {
	if query == "" {
		return nil, errors.New("empty query")
	}
	paths, err := a.listFiles()
	if err != nil {
		return nil, err
	}
	query = strings.ToLower(query)
	matches := []map[string]any{}
	for _, p := range paths {
		if !isMarkdown(p) {
			continue
		}
		b, err := fs.ReadFile(a.docs, p)
		if err != nil {
			continue
		}
		for i, line := range strings.Split(string(b), "\n") {
			if strings.Contains(strings.ToLower(line), query) {
				matches = append(matches, map[string]any{"path": p, "line": i + 1, "text": capped(line, 300)})
				if len(matches) == maxMatches {
					return matches, nil
				}
			}
		}
	}
	return matches, nil
}

func (a *agent) dataset(id string) *bigquery.Dataset {
	if project, ds, ok := strings.Cut(id, "."); ok {
		return a.bq.DatasetInProject(project, ds)
	}
	return a.bq.Dataset(id)
}

// schemaTTL is how long a schema lookup is reused before BigQuery is asked again.
const schemaTTL = time.Hour

// schema answers bq_schema from the cache, or looks it up and caches it.
// Failed lookups are not cached.
func (a *agent) schema(ctx context.Context, dataset, table string) (any, error) {
	key := dataset + "/" + table
	if res, ok := a.schemas.Get(key); ok {
		log.Printf("bq_schema %q: from cache", key)
		return res, nil
	}
	res, err := a.lookupSchema(ctx, dataset, table)
	if err != nil {
		return nil, err
	}
	a.schemas.Set(key, res, schemaTTL)
	log.Printf("bq_schema %q: looked up, cached for %s", key, schemaTTL)
	return res, nil
}

// lookupSchema lists datasets and tables from the allowed list, and reads a
// table's columns from BigQuery only when the table is on it.
func (a *agent) lookupSchema(ctx context.Context, dataset, table string) (any, error) {
	if dataset == "" {
		datasets := []string{}
		for _, name := range a.allowed.names {
			if ds := name[:strings.LastIndex(name, ".")]; !slices.Contains(datasets, ds) {
				datasets = append(datasets, ds)
			}
		}
		return map[string]any{"datasets": datasets}, nil
	}
	if !strings.Contains(dataset, ".") {
		dataset = a.project + "." + dataset
	}
	if table == "" {
		tables := []string{}
		for _, name := range a.allowed.names {
			if t, ok := strings.CutPrefix(name, dataset+"."); ok {
				tables = append(tables, t)
			}
		}
		if len(tables) == 0 {
			return nil, fmt.Errorf("no allowed table is in %s; call bq_schema without arguments to see the datasets", dataset)
		}
		return map[string]any{"tables": tables}, nil
	}
	if !a.allowed.set[dataset+"."+table] {
		return nil, fmt.Errorf("%s.%s is not on the allowed list; call bq_schema with the dataset to see its allowed tables", dataset, table)
	}
	md, err := a.dataset(dataset).Table(table).Metadata(ctx)
	if err != nil {
		return nil, err
	}
	return map[string]any{"description": md.Description, "rows": md.NumRows, "columns": columns(md.Schema)}, nil
}

func columns(schema bigquery.Schema) []map[string]any {
	out := []map[string]any{}
	for _, f := range schema {
		col := map[string]any{"name": f.Name, "type": string(f.Type)}
		if f.Repeated {
			col["repeated"] = true
		}
		if f.Description != "" {
			col["description"] = f.Description
		}
		if len(f.Schema) > 0 {
			col["fields"] = columns(f.Schema)
		}
		out = append(out, col)
	}
	return out
}

// query runs one SELECT. A dry run first tells the statement's kind and what
// it scans, so anything that writes is refused, and the user accepts or
// rejects the cost, before the query runs.
func (a *agent) query(ctx context.Context, id, sql string, confirm confirmFunc) (any, error) {
	q := a.bq.Query(sql)
	q.DryRun = true
	job, err := q.Run(ctx)
	if err != nil {
		return nil, err
	}
	stats, _ := job.LastStatus().Statistics.Details.(*bigquery.QueryStatistics)
	if stats == nil || stats.StatementType != "SELECT" {
		return nil, errors.New("only a single SELECT statement is allowed")
	}
	var reads []string
	for _, t := range stats.ReferencedTables {
		reads = append(reads, t.ProjectID+"."+t.DatasetID+"."+t.TableID)
	}
	log.Printf("[%s] query reads %d tables: %s", id, len(reads), strings.Join(reads, ", "))
	if err := a.allowed.check(sql, stats.ReferencedTables); err != nil {
		log.Printf("[%s] query refused: %v", id, err)
		return nil, err
	}
	log.Printf("[%s] query scans %d bytes; waiting for the user's decision", id, stats.TotalBytesProcessed)
	ok, err := confirm(ctx, sql, stats.TotalBytesProcessed)
	if err != nil {
		return nil, err
	}
	log.Printf("[%s] query accepted: %t", id, ok)
	if !ok {
		return nil, errors.New("the user rejected this query because of its cost; do not run it again, propose a cheaper query or ask the user what to do")
	}
	q.DryRun = false
	q.MaxBytesBilled = maxBytesBilled
	it, err := q.Read(ctx)
	if err != nil {
		return nil, err
	}
	rows := [][]bigquery.Value{}
	truncated := false
	for {
		var row []bigquery.Value
		err := it.Next(&row)
		if err == iterator.Done {
			break
		}
		if err != nil {
			return nil, err
		}
		if len(rows) == maxRows {
			truncated = true
			break
		}
		rows = append(rows, row)
	}
	names := []string{}
	for _, f := range it.Schema {
		names = append(names, f.Name)
	}
	return map[string]any{"columns": names, "rows": rows, "truncated": truncated, "bytes_processed": stats.TotalBytesProcessed}, nil
}

func renderChart(emit emitFunc, kind, title string, data [][]any, options map[string]any) (any, error) {
	if !slices.Contains(chartTypes, kind) {
		return nil, fmt.Errorf("type must be one of %s", strings.Join(chartTypes, ", "))
	}
	if len(data) < 2 {
		return nil, errors.New("data needs a row of labels and at least one row of values")
	}
	if options == nil {
		options = map[string]any{}
	}
	if _, ok := options["title"]; !ok && title != "" && kind != "table" {
		options["title"] = title
	}
	d, err := json.Marshal(data)
	if err != nil {
		return nil, err
	}
	o, err := json.Marshal(options)
	if err != nil {
		return nil, err
	}
	emit(Part{Kind: "chart", Text: title, Chart: &Chart{Type: kind, Data: string(d), Options: string(o)}})
	return "The chart is now visible to the user.", nil
}
