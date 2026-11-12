package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/bilus/bennu"
	"github.com/bilus/bennu/form"
	"google.golang.org/genai"
)

// promptForm is the chat input.
type promptForm struct {
	form.Form
	Message string `form:"message"`
}

func (p *promptForm) Changed(lv bennu.Ctx) {}

// Chart goes to <google-chart> as attributes; Data and Options are JSON.
type Chart struct {
	Type    string
	Data    string
	Options string
}

// Part is one piece of a message, in the order the agent produced it.
type Part struct {
	ID    string
	Kind  string // "text", "tool", "chart" or "error"
	Text  string // the text, or a tool call's label, such as "Read"
	Chart *Chart

	Detail string // what a tool call worked on, such as a path
	Code   string // a tool call's longer input, such as SQL, shown folded
}

type Message struct {
	ID    string
	Role  string // "user" or "assistant"
	Parts []*Part
}

func (m *Message) add(kind, text string, chart *Chart) {
	m.addPart(Part{Kind: kind, Text: text, Chart: chart})
}

func (m *Message) addPart(p Part) {
	p.ID = m.ID + "-" + strconv.Itoa(len(m.Parts))
	m.Parts = append(m.Parts, &p)
}

// turn is one answer in the making. The agent's goroutine writes to it and
// Poll reads from it, so the page's own state has one writer: its handlers.
type turn struct {
	out    *Message // the message the answer goes to
	cancel context.CancelFunc

	mu      sync.Mutex
	parts   []Part           // produced and not yet shown
	history []*genai.Content // set when the answer is complete
	done    bool

	asking   *Approval // the query that waits for the user's decision
	decision chan bool // the user's decision on it
}

// Approval is a query that waits for the user to accept or reject its cost.
type Approval struct {
	SQL  string
	Size string // what the query scans
	Cost string // an estimate at the on-demand price
}

// confirm shows the query's cost on the page and waits for the user to
// accept or reject it. Cancelling the turn ends the wait.
func (t *turn) confirm(ctx context.Context, sql string, bytes int64) (bool, error) {
	t.mu.Lock()
	t.asking = &Approval{SQL: sql, Size: formatBytes(bytes), Cost: formatCost(bytes)}
	t.mu.Unlock()
	defer func() {
		t.mu.Lock()
		t.asking = nil
		t.mu.Unlock()
	}()
	select {
	case ok := <-t.decision:
		return ok, nil
	case <-ctx.Done():
		return false, ctx.Err()
	}
}

func (t *turn) emit(p Part) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.parts = append(t.parts, p)
}

type chat struct {
	Prompt   promptForm
	Messages []*Message
	Busy     bool // an answer is in the making; the page polls while it is
	Asking   bool // a query waits for the user's decision
	Approval Approval
	seq      int
	history  []*genai.Content // what the model sees
	turn     *turn
}

func mountChat(lv bennu.Ctx) (*chat, error) {
	c := &chat{}
	c.message("assistant").add("text", "Hi! Ask me about your data. I can read the docs, query BigQuery and draw charts.", nil)
	return c, nil
}

func (c *chat) message(role string) *Message {
	c.seq++
	m := &Message{ID: "m" + strconv.Itoa(c.seq), Role: role}
	c.Messages = append(c.Messages, m)
	return m
}

// Send starts one turn of the agent and returns at once. The LiveView client
// reloads the page when an event takes over 30 seconds, so the answer is
// made in a goroutine and Poll brings it to the page.
func (c *chat) Send(lv bennu.Ctx) {
	text := strings.TrimSpace(c.Prompt.Message)
	if text == "" || c.Busy {
		return
	}
	c.Prompt = promptForm{}
	c.message("user").add("text", text, nil)

	// The answer outlives the event, so it does not use the event's context.
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	t := &turn{out: c.message("assistant"), cancel: cancel, decision: make(chan bool)}
	c.turn, c.Busy = t, true
	history := append(c.history[:len(c.history):len(c.history)], genai.NewContentFromText(text, genai.RoleUser))
	id := t.out.ID

	go func() {
		defer cancel()
		start := time.Now()
		log.Printf("[%s] question: %q (history: %d messages)", id, text, len(history)-1)
		history, err := theAgent.answer(ctx, id, history, t.emit, t.confirm)
		if errors.Is(err, context.Canceled) {
			log.Printf("[%s] stopped by the user after %s", id, time.Since(start).Round(time.Millisecond))
			t.emit(Part{Kind: "stopped", Text: "Stopped."})
			history = nil // the model does not see a stopped turn
		} else if err != nil {
			log.Printf("[%s] failed after %s: %v", id, time.Since(start).Round(time.Millisecond), err)
			t.emit(Part{Kind: "error", Text: err.Error()})
			history = nil // a half-finished turn would break the next request
		} else {
			log.Printf("[%s] answered in %s", id, time.Since(start).Round(time.Millisecond))
		}
		t.mu.Lock()
		t.history, t.done = history, true
		t.mu.Unlock()
	}()
}

// Poll moves what the agent has produced since the last poll to the page.
// A script in the page clicks the poll button while it is there.
func (c *chat) Poll(lv bennu.Ctx) {
	t := c.turn
	if t == nil {
		c.Busy = false
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, p := range t.parts {
		t.out.addPart(p)
	}
	t.parts = nil
	c.Asking, c.Approval = t.asking != nil, Approval{}
	if t.asking != nil {
		c.Approval = *t.asking
	}
	if t.done {
		if t.history != nil {
			c.history = t.history
		}
		c.turn, c.Busy = nil, false
	}
}

// Stop cancels the answer in the making: the model call, a running query or
// the wait for a decision on a query. Poll then shows that it stopped.
func (c *chat) Stop(lv bennu.Ctx) {
	if c.turn != nil {
		c.turn.cancel()
	}
}

// Accept lets the waiting query run.
func (c *chat) Accept(lv bennu.Ctx) { c.decide(true) }

// Reject tells the agent that the user refused the waiting query.
func (c *chat) Reject(lv bennu.Ctx) { c.decide(false) }

func (c *chat) decide(ok bool) {
	if c.turn == nil || !c.Asking {
		return
	}
	c.Asking, c.Approval = false, Approval{}
	// A second click, or a click after the turn ended, finds no one waiting.
	select {
	case c.turn.decision <- ok:
	default:
	}
}

func (c *chat) Clear(lv bennu.Ctx) {
	if c.turn != nil {
		c.turn.cancel()
	}
	c.Messages, c.history, c.turn, c.Busy = nil, nil, nil, false
	c.Asking, c.Approval = false, Approval{}
}

// pricePerTiB is BigQuery's on-demand price in US dollars, in the US
// multi-region. Other regions and capacity pricing differ, so the cost shown
// is an estimate.
const pricePerTiB = 6.25

func formatBytes(n int64) string {
	units := []string{"B", "KiB", "MiB", "GiB", "TiB"}
	v, i := float64(n), 0
	for v >= 1024 && i < len(units)-1 {
		v, i = v/1024, i+1
	}
	if i == 0 {
		return fmt.Sprintf("%d B", n)
	}
	return fmt.Sprintf("%.1f %s", v, units[i])
}

func formatCost(n int64) string {
	cost := float64(n) / (1 << 40) * pricePerTiB
	switch {
	case n == 0:
		return "free (nothing to scan, or a cached result)"
	case cost < 0.01:
		return "under $0.01"
	}
	return fmt.Sprintf("about $%.2f", cost)
}
