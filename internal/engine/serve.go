// Code generated from BOOK.org by make tangle. DO NOT EDIT.

package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"log/slog"
	"net/url"

	"github.com/bilus/bennu/internal/effect"
	"github.com/bilus/bennu/internal/event"
	"github.com/bilus/bennu/internal/eventlog"
	"github.com/bilus/bennu/internal/interpreter"
	"github.com/bilus/bennu/internal/message"
	"github.com/bilus/bennu/internal/native"
	"github.com/bilus/bennu/internal/safe"
	"github.com/bilus/bennu/internal/token"
	"github.com/bilus/bennu/internal/wire"
)

// socket reads messages through the same method as gorilla's connection.
// Close ends a pending read and fails later writes. A *websocket.Conn satisfies this interface.
type socket interface {
	ReadMessage() (int, []byte, error)
	Close() error
}

// Serve runs the views on one connection, reading from in and writing each
// frame to out in one Write. Supply a concurrency-safe out: the loop and
// reply pump write concurrently without an engine lock. Cancellation,
// malformed frame JSON, and read or write errors end Serve. Recovery confines
// a panic during frame handling to its topic and an encoding failure to its
// view. A panic outside that recovery in the loop, reader or reply pump
// returns an internal error. Serve then closes in, and returns once all native
// connection processes have ended. It returns nil once the engine is stopped.
func (e *Engine) Serve(ctx context.Context, in socket, out io.Writer) error {
	return safe.Run(func() error { return e.serve(ctx, in, out) })
}

// serve handles incoming frames and waits for cancellation or an error.
// It starts the reader and reply pump through safe.Go.
func (e *Engine) serve(ctx context.Context, in socket, out io.Writer) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	procs, ok := e.openConn()
	if !ok {
		_ = in.Close()
		return nil
	}
	defer e.closeConn(procs)
	// NOTE: Before closeConn, which waits for the running handlers, so the browser can connect again at once.
	defer in.Close()
	written := safe.Go(func() error { return writeReplies(out, procs.Replies()) })
	reads := make(chan []byte)
	readDone := safe.Go(func() error { return readAll(in, reads, ctx.Done()) })
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-e.stopped:
			return nil
		case err := <-written:
			return err
		case err := <-readDone:
			return err
		case data := <-reads:
			var f wire.Frame
			if err := json.Unmarshal(data, &f); err != nil {
				return fmt.Errorf("bad frame: %w", err)
			}
			if err := e.serveFrame(procs, out, f); err != nil {
				return err
			}
		}
	}
}

// readAll sends message data to reads and returns the first read error.
// Closing done stops a pending send. It does not interrupt a read.
func readAll(in socket, reads chan<- []byte, done <-chan struct{}) error {
	for {
		_, data, err := in.ReadMessage()
		if err != nil {
			return err
		}
		select {
		case reads <- data:
		case <-done:
			return nil
		}
	}
}

// serveFrame recovers panics from handleFrame and crashes f's topic.
// Returned errors propagate to Serve and end the connection.
func (e *Engine) serveFrame(procs *native.Conn[[][]byte], out io.Writer, f wire.Frame) error {
	err := safe.Run(func() error { return e.handleFrame(procs, out, f) })
	var panicked *safe.PanicError
	if errors.As(err, &panicked) {
		log.Printf("frame on %s: %v", f.Topic, err)
		return e.crashTopic(procs, out, f, interpreter.PhaseInternal, err)
	}
	return err
}

// handleFrame routes a parsed frame to view processes or replies through
// writeFrame. It sends empty replies for heartbeats and leaves, and an error
// reply with reason "stale" for a rejected join, or "unauthorized" for one
// with a redirect to a URL outside the group of the token's view.
// A payload decoding failure crashes the view through crashTopic. A failed
// write returns an error to Serve.
func (e *Engine) handleFrame(procs *native.Conn[[][]byte], out io.Writer, f wire.Frame) error {
	empty := json.RawMessage(`{}`)
	switch {
	case f.Event == "phx_join":
		claims, page, err := joinClaims(e.signer, f.Payload)
		if err == nil {
			err = e.spawnJoin(procs, f, claims, page)
		}
		if errors.Is(err, errOtherLiveSession) {
			// The client then loads the page over HTTP, so its middleware runs.
			return writeFrame(out, wire.ErrorReply(f, "unauthorized"))
		}
		if err != nil {
			// Reloading gives the client tokens signed by this server.
			// The stale reply triggers that reload without exposing
			// the verification error.
			log.Println("join:", err)
			return writeFrame(out, wire.ErrorReply(f, "stale"))
		}
		return nil
	case f.Topic == "phoenix":
		return writeFrame(out, wire.Reply(f, empty))
	case f.Event == "phx_leave":
		procs.CloseSession(f.Topic)
		return writeFrame(out, wire.Reply(f, empty))
	default:
		m, err := e.buildEventMessage(f)
		if err != nil {
			log.Printf("event on %s: %v", f.Topic, err)
			return e.crashTopic(procs, out, f, interpreter.PhaseClientEvent, err)
		}
		procs.Deliver(m)
		return nil
	}
}

// crashTopic sends f's process a Failure with phase and err, so its normal
// crash path replies and notifies its debug subscribers. For a join or a
// failed delivery, crashTopic closes the topic and writes the reply itself.
// That direct reply produces no debug event.
func (e *Engine) crashTopic(procs *native.Conn[[][]byte], out io.Writer, f wire.Frame, phase string, err error) error {
	if f.Event != "phx_join" && procs.Deliver(message.NewMessage(f.Topic, f.JoinRef, f.Ref, event.NewFailure(phase, err))) {
		return nil
	}
	procs.CloseSession(f.Topic)
	if f.Event == "phx_join" {
		phase = interpreter.PhaseJoin
	}
	reply := message.NewReply(f.Topic, f.JoinRef, f.Ref, []effect.Effect{effect.NewCrashOf(phase, err)})
	frames, err := buildReplyFrames(reply, e.suppressCrash(f.Topic))
	if err != nil {
		return err
	}
	for _, frame := range frames {
		if err := writeFrame(out, frame); err != nil {
			return err
		}
	}
	return nil
}

// writeFrame encodes f, then calls out.Write once without taking a lock.
func writeFrame(out io.Writer, f wire.Frame) error {
	data, err := json.Marshal(f)
	if err != nil {
		return err
	}
	_, err = out.Write(data)
	return err
}

// encodeReply translates and marshals each frame for one Write. The view's
// worker calls it under recovery so an encoding panic crashes only that view.
func (e *Engine) encodeReply(r message.Reply) ([][]byte, error) {
	frames, err := buildReplyFrames(r, e.suppressCrash(r.Topic))
	if err != nil {
		return nil, fmt.Errorf("reply on %s: %w", r.Topic, err)
	}
	encoded := make([][]byte, 0, len(frames))
	for _, f := range frames {
		data, err := json.Marshal(f)
		if err != nil {
			return nil, err
		}
		encoded = append(encoded, data)
	}
	return encoded, nil
}

// writeReplies writes frames already encoded by workers, one Write per
// frame. It ends when replies closes or returns the first write error.
func writeReplies(out io.Writer, replies <-chan [][]byte) error {
	for frames := range replies {
		for _, data := range frames {
			if _, err := out.Write(data); err != nil {
				return err
			}
		}
	}
	return nil
}

// joinClaims verifies the session and optional static tokens in a join.
// It returns the session's claims and the client's unsigned URLs.
func joinClaims(
	signer token.Signer,
	payload []byte,
) (
	sessionToken,
	joinPage,
	error,
) {
	var body struct {
		Session string `json:"session"`
		Static  string `json:"static"`
		joinPage
	}
	if err := json.Unmarshal(payload, &body); err != nil {
		return sessionToken{}, joinPage{}, fmt.Errorf("join payload: %w", err)
	}
	var claims sessionToken
	if err := signer.Verify(body.Session, &claims); err != nil {
		return sessionToken{}, joinPage{}, fmt.Errorf("session token: %w", err)
	}
	if body.Static != "" {
		var static staticToken
		if err := signer.Verify(body.Static, &static); err != nil {
			return sessionToken{}, joinPage{}, fmt.Errorf("static token: %w", err)
		}
		if static.View != claims.View {
			return sessionToken{}, joinPage{}, errors.New("static token: another view's")
		}
	}
	return claims, body.joinPage, nil
}

// joinPage holds the page's URL in a join. Redirect replaces URL after a live redirect,
// also when the client connects again.
type joinPage struct {
	URL      string `json:"url"`
	Redirect string `json:"redirect"`
}

// errOtherLiveSession reports a redirect to a URL without a view of the token's group.
var errOtherLiveSession = errors.New("the redirect leads to no view of the same group")

// warnPageLoad logs why a redirect from the view needs a page load. The route is "" for a URL without a view.
func warnPageLoad(view, route, pageURL string) {
	target := "a view of another group"
	if route == "" {
		target = "a URL without a view"
	}
	to := ""
	if u, err := url.Parse(pageURL); err == nil {
		to = eventlog.FormatURL(u)
	}
	slog.Warn("a link to "+target+" loads the page over HTTP", "from", view, "to", to)
}

// spawnJoin validates the topic against viewID of the verified view,
// then boots and spawns an interpreter with the view's debug subscribers.
// For a redirect, it starts the view at that URL, with the token's topic and session values.
// For a redirect outside the token's group, it logs a warning and returns errOtherLiveSession.
func (e *Engine) spawnJoin(procs *native.Conn[[][]byte], f wire.Frame, claims sessionToken, page joinPage) error {
	view, pageURL, route := claims.View, page.URL, e.findRoute(page.URL)
	switch {
	case page.Redirect != "":
		pageURL, route = page.Redirect, e.findRoute(page.Redirect)
		if !e.shareLiveSession(view, route) {
			warnPageLoad(view, route, pageURL)
			return errOtherLiveSession
		}
		view = route
	case view == e.devtoolsName():
		route = view // devtools is on the page of any view
	}
	join := message.NewEnvelope(f.Topic, f.JoinRef, f.Ref, event.Join{
		View: view, Route: route, URL: pageURL, Session: claims.Session,
	})
	// Bind the topic to the signed view name through the same ID
	// that identifies the dead render's container.
	if f.Topic != topicOf(claims.View) {
		return fmt.Errorf("topic %s is not the token's view", f.Topic)
	}
	v, err := e.BootView(view)
	if err != nil {
		return err
	}

	procs.Spawn(v, join, e.debugSubscribers(view)...)
	return nil
}
