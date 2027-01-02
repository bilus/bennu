// Code generated from BOOK.org by make tangle. DO NOT EDIT.

package engine

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"

	"github.com/bilus/bennu/internal/effect"
	"github.com/bilus/bennu/internal/event"
	"github.com/bilus/bennu/internal/interpreter"
	"github.com/bilus/bennu/internal/message"
	"github.com/bilus/bennu/internal/tree"
	"github.com/bilus/bennu/internal/wire"
)

// buildEventMessage converts a frame into the message of a client event or a patch.
func (e *Engine) buildEventMessage(f wire.Frame) (message.AnyMessage, error) {
	if f.Event == "live_patch" {
		return e.buildPatchMessage(f)
	}
	return buildClientEventMessage(f)
}

// buildClientEventMessage reads the method and the values of an event frame.
func buildClientEventMessage(f wire.Frame) (message.AnyMessage, error) {
	var body struct {
		Event string          `json:"event"`
		Value json.RawMessage `json:"value"`
		Meta  map[string]any  `json:"meta"`
	}
	if err := json.Unmarshal(f.Payload, &body); err != nil {
		return message.AnyMessage{}, fmt.Errorf("event payload: %w", err)
	}
	values := map[string][]string{}
	switch {
	case len(body.Value) > 0 && body.Value[0] == '{':
		var raw map[string]any
		if err := json.Unmarshal(body.Value, &raw); err != nil {
			return message.AnyMessage{}, fmt.Errorf("event value: %w", err)
		}
		for k, v := range raw {
			values[k] = []string{valueText(v)}
		}
	case len(body.Value) > 0 && body.Value[0] == '"':
		var encoded string
		if err := json.Unmarshal(body.Value, &encoded); err != nil {
			return message.AnyMessage{}, fmt.Errorf("event value: %w", err)
		}
		sent, err := formValues(encoded)
		if err != nil {
			return message.AnyMessage{}, err
		}
		values = sent
	}
	for k, v := range body.Meta {
		values[k] = []string{valueText(v)}
	}
	method, err := event.TargetMethod(body.Event)
	if err != nil {
		return message.AnyMessage{}, err
	}
	return message.NewMessage(f.Topic, f.JoinRef, f.Ref, event.NewClientEvent(method, values)), nil
}

// buildPatchMessage reads the URL of a live_patch frame and finds its route.
func (e *Engine) buildPatchMessage(f wire.Frame) (message.AnyMessage, error) {
	var body struct {
		URL string `json:"url"`
	}
	if err := json.Unmarshal(f.Payload, &body); err != nil {
		return message.AnyMessage{}, fmt.Errorf("live_patch payload: %w", err)
	}
	u, err := url.Parse(body.URL)
	if err != nil {
		return message.AnyMessage{}, fmt.Errorf("live_patch url: %w", err)
	}
	return message.NewMessage(f.Topic, f.JoinRef, f.Ref, event.NewPatch(e.findRoute(body.URL), u)), nil
}

// valueText is a JSON value as the text it was written as.
func valueText(v any) string {
	switch v := v.(type) {
	case string:
		return v
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(v)
	default:
		return fmt.Sprint(v)
	}
}

// formValues parses a form event's query string, retaining every value for each key.
func formValues(encoded string) (map[string][]string, error) {
	query, err := url.ParseQuery(encoded)
	if err != nil {
		return nil, fmt.Errorf("event form value: %w", err)
	}
	return query, nil
}

// liveviewVersion is the client version the join reply names.
const liveviewVersion = "1.2.8"

// buildReplyFrames turns a process's reply into the frames to write, in order.
// With suppressCrash, a crash gets an ok reply instead of an error.
func buildReplyFrames(r message.Reply, suppressCrash bool) ([]wire.Frame, error) {
	t := newTranslator(wire.Frame{JoinRef: r.JoinRef, Ref: r.Ref, Topic: r.Topic}, suppressCrash)
	for _, e := range r.Effects {
		e.Accept(t)
	}
	return t.frames, t.err
}

// translator is the visitor collecting a reply's frames, keeping the
// first error.
type translator struct {
	request wire.Frame
	// suppressCrash answers a crash with an ok reply, so the client neither
	// reloads the page nor joins again.
	suppressCrash bool
	frames        []wire.Frame
	err           error
}

func newTranslator(request wire.Frame, suppressCrash bool) *translator {
	return &translator{request: request, suppressCrash: suppressCrash}
}

// add appends a frame, unless an earlier output failed.
func (t *translator) add(f wire.Frame) {
	if t.err == nil {
		t.frames = append(t.frames, f)
	}
}

func (t *translator) VisitRender(r effect.Render) {
	rendered, err := wire.Rendered(r.Tree)
	if err != nil {
		t.err = err
		return
	}
	t.add(wire.Reply(t.request, fmt.Appendf(nil, `{"rendered":%s,"liveview_version":%q}`, rendered, liveviewVersion)))
}

func (t *translator) VisitMorph(m effect.Morph) {
	diff, err := wire.Diff(m.Change)
	if err != nil {
		t.err = err
		return
	}
	if t.request.Ref == "" {
		// Without a request ref, send the change as a diff push.
		t.add(wire.Push(t.request.Topic, t.request.JoinRef, "diff", diff))
		return
	}
	t.add(wire.Reply(t.request, fmt.Appendf(nil, `{"diff":%s}`, diff)))
}

// VisitLinkRedirect replies with link_redirect. The client then sends a join with a redirect.
func (t *translator) VisitLinkRedirect(effect.LinkRedirect) {
	t.add(wire.Reply(t.request, json.RawMessage(`{"link_redirect":true}`)))
}

func (t *translator) VisitCrash(c effect.Crash) {
	join := c.Report.Phase == interpreter.PhaseJoin
	switch {
	case t.suppressCrash && join:
		// An error reply would make the client reload the page and drop
		// devtools, which shows this crash.
		t.VisitRender(effect.NewRender(tree.New([]string{""})))
	case t.suppressCrash && t.request.Ref != "":
		// The client keeps the page as it was, beside the crash in devtools.
		t.add(wire.Reply(t.request, json.RawMessage(`{"diff":{}}`)))
	case t.suppressCrash:
		// Nothing awaits a reply, and any frame would change the page.
	case join:
		// A failed join receives an error reply with the reason.
		t.add(wire.ErrorReply(t.request, "join crashed"))
	default:
		t.add(wire.Crashed(t.request.Topic, t.request.JoinRef))
	}
}

// VisitWarn adds no frame, since the native engine sends the warnings as debug events.
func (t *translator) VisitWarn(effect.Warn) {}
