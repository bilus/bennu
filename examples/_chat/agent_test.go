package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"google.golang.org/genai"
)

// emptyReply is how Gemini sometimes ends a turn: one part of empty text
// that carries only a thought signature.
const emptyReply = `{"text": "", "thoughtSignature": "c2lnbmF0dXJl"}`

func TestEmptyReplyIsAskedAgainAndKeptOutOfHistory(t *testing.T) {
	g := newGemini(t, emptyReply, `{"text": "Three."}`)
	var shown []string

	history, err := g.agent.answer(context.Background(), "t1", question("How many?"),
		func(p Part) { shown = append(shown, p.Kind+" "+p.Text) }, nil)

	if err != nil || strings.Join(shown, " | ") != "text Three." {
		t.Fatalf("shown %q, error %v; want the answer the model gave when asked again", shown, err)
	}
	if !strings.Contains(g.requests[1], emptyReplyNote) {
		t.Fatalf("the second request was %s, want it to carry the note that asks for the answer", g.requests[1])
	}
	for i, c := range history {
		for _, p := range c.Parts {
			if p.Text == "" && p.FunctionCall == nil && p.FunctionResponse == nil {
				t.Fatalf("history[%d] holds a part without data, which the next request would be refused for", i)
			}
		}
	}
}

func TestEmptyRepliesApartAreEachAskedAgain(t *testing.T) {
	list := `{"functionCall": {"name": "list_files", "args": {}}}`
	g := newGemini(t, emptyReply, list, emptyReply, list, emptyReply, emptyReply, `{"text": "Three."}`)
	var shown []string

	_, err := g.agent.answer(context.Background(), "t1", question("How many?"),
		func(p Part) { shown = append(shown, p.Kind+" "+p.Text) }, nil)

	if want := "tool Listed files | tool Listed files | text Three."; err != nil || strings.Join(shown, " | ") != want {
		t.Fatalf("shown %q, error %v; want %q: only empty replies in a row count against the limit", shown, err, want)
	}
}

func TestRepeatedEmptyRepliesFailTheTurn(t *testing.T) {
	g := newGemini(t, emptyReply, emptyReply, emptyReply, `{"text": "Too late."}`)

	_, err := g.agent.answer(context.Background(), "t1", question("How many?"), func(Part) {}, nil)

	if err == nil || !strings.Contains(err.Error(), "empty answer") {
		t.Fatalf("error = %v, want the turn to fail on the empty answer", err)
	}
	if len(g.requests) != 1+maxEmptyReplies {
		t.Fatalf("the model was called %d times, want %d: the first call and %d more", len(g.requests), 1+maxEmptyReplies, maxEmptyReplies)
	}
}

func question(text string) []*genai.Content {
	return []*genai.Content{genai.NewContentFromText(text, genai.RoleUser)}
}

// gemini stands in for the model's endpoint: it answers each request with
// the next of its scripted parts and keeps the request bodies.
type gemini struct {
	agent    *agent
	requests []string
}

func newGemini(t *testing.T, parts ...string) *gemini {
	t.Helper()
	g := &gemini{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		g.requests = append(g.requests, string(body))
		if len(g.requests) > len(parts) {
			http.Error(w, "the script has no more replies", http.StatusInternalServerError)
			return
		}
		var part json.RawMessage = []byte(parts[len(g.requests)-1])
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"candidates": [{"content": {"role": "model", "parts": [%s]}, "finishReason": "STOP"}]}`, part)
	}))
	t.Cleanup(srv.Close)
	client, err := genai.NewClient(context.Background(), &genai.ClientConfig{
		Backend:     genai.BackendGeminiAPI,
		APIKey:      "test",
		HTTPOptions: genai.HTTPOptions{BaseURL: srv.URL},
	})
	if err != nil {
		t.Fatal(err)
	}
	g.agent = &agent{client: client, model: "test-model", docs: mdFS{fstest.MapFS{"AGENTS.md": {Data: []byte("# Start here\n")}}}}
	return g
}
