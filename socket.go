// Code generated from BOOK.org by make tangle. DO NOT EDIT.

package bennu

import (
	"errors"
	"log"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

// upgrader turns a request into a WebSocket connection.
var upgrader websocket.Upgrader

// Socket returns the live WebSocket route and its handler.
// Register both with mux.Handle(app.Socket()). The route stands under
// "/live", or under the path of WithSocketPath.
func (app App) Socket() (string, http.Handler) {
	// The client adds the transport's name to the socket's address.
	return "GET " + app.socketPath + "/websocket", http.HandlerFunc(app.serveSocket)
}

// idleTimeout ends the connection of a browser that vanished without closing it.
// NOTE: It exceeds heartbeatIntervalMs of phoenix.js, the 30 seconds between two heartbeats of a page.
const idleTimeout = 60 * time.Second

// serveSocket upgrades a request with the supported serializer version
// and delegates the connection to the engine, which closes it.
// It logs errors other than WebSocket closure and silence.
func (app App) serveSocket(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("vsn") != "2.0.0" {
		http.Error(w, "unsupported vsn", http.StatusBadRequest)
		return
	}
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	if err := app.engine.Serve(r.Context(), wsReader{conn: conn}, newWSWriter(conn)); err != nil && !closed(err) {
		log.Println("socket:", err)
	}
}

// wsReader fails a read when the browser sends nothing for idleTimeout.
type wsReader struct {
	conn *websocket.Conn
}

func (r wsReader) ReadMessage() (int, []byte, error) {
	if err := r.conn.SetReadDeadline(time.Now().Add(idleTimeout)); err != nil {
		return 0, nil, err
	}
	return r.conn.ReadMessage()
}

func (r wsReader) Close() error { return r.conn.Close() }

// wsWriter holds a gorilla connection and a mutex for concurrent writes.
// Its Write method locks around each text message to satisfy gorilla's
// limit of one concurrent writer per connection.
type wsWriter struct {
	mu   sync.Mutex
	conn *websocket.Conn
}

func newWSWriter(conn *websocket.Conn) *wsWriter { return &wsWriter{conn: conn} }

// Write holds the mutex while sending p as one WebSocket text message.
// It fails when the browser takes nothing of p for idleTimeout.
func (w *wsWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if err := w.conn.SetWriteDeadline(time.Now().Add(idleTimeout)); err != nil {
		return 0, err
	}
	if err := w.conn.WriteMessage(websocket.TextMessage, p); err != nil {
		return 0, err
	}
	return len(p), nil
}

// closed recognizes gorilla close errors, ErrCloseSent and a passed idleTimeout.
func closed(err error) bool {
	var ce *websocket.CloseError
	var ne net.Error
	return errors.As(err, &ce) || errors.Is(err, websocket.ErrCloseSent) || errors.As(err, &ne) && ne.Timeout()
}
