package emit

import (
	"cmp"
	"slices"
	"strings"

	parser "github.com/a-h/templ/parser/v2"

	"github.com/bilus/bennu/internal/generator2/info"
)

// dispatchTable is the table of one state type: the events that its
// methods handle.
type dispatchTable struct {
	file     string           // the templ file of the first template with a handler of the type
	ctx      info.Param       // the Ctx parameter of a template with the state
	receiver info.Param       // the state, as a template's parameter
	methods  []dispatchMethod // sorted by name, each once
}

// dispatchMethod is the method that a dispatch entry calls.
type dispatchMethod interface {
	Method() string
	ValueParams() []info.Param
}

var _ dispatchMethod = info.HandlerAttribute{}

// dispatchTables returns one table per type of a handler's receiver in the
// package, sorted by the type as written. The first templ file with a
// handler of the type holds its table.
//
//	c.Inc in cell.templ and c.Dec in page.templ, of c *Counter    one table of *Counter in cell.templ, with Dec and Inc
func dispatchTables(p *info.Package) []dispatchTable {
	byType := map[string]dispatchTable{}
	for _, f := range p.Files() {
		for _, n := range f.Tree().Nodes {
			node, ok := n.(*parser.HTMLTemplate)
			if !ok {
				continue
			}
			for _, h := range p.LookupHandlers(node) {
				addDispatchMethod(byType, f, h)
			}
		}
	}
	tables := make([]dispatchTable, 0, len(byType))
	for _, table := range byType {
		tables = append(tables, table)
	}
	slices.SortFunc(tables, func(a, b dispatchTable) int {
		return cmp.Compare(a.receiver.Type().String(), b.receiver.Type().String())
	})
	return tables
}

// addDispatchMethod adds a handler's method to the table of its receiver's
// type, once.
func addDispatchMethod(byType map[string]dispatchTable, f info.TemplFile, h info.HandlerAttribute) {
	key := h.Receiver().Type().String()
	table, ok := byType[key]
	if !ok {
		table = dispatchTable{file: f.Path(), ctx: h.Ctx(), receiver: h.Receiver(), methods: nil}
	}
	if !slices.ContainsFunc(table.methods, func(m dispatchMethod) bool { return m.Method() == h.Method() }) {
		table.methods = append(table.methods, h)
		slices.SortFunc(table.methods, func(a, b dispatchMethod) int { return cmp.Compare(a.Method(), b.Method()) })
	}
	byType[key] = table
}

// valueKey returns the event key for a parameter. The browser's HTML parser
// lowercases ASCII letters in attribute names. The Phoenix client strips the
// phx-value- prefix.
//
//	itemID    itemid
func valueKey(p info.Param) string {
	return strings.Map(func(r rune) rune {
		if 'A' <= r && r <= 'Z' {
			return r + 'a' - 'A'
		}
		return r
	}, p.Name())
}
