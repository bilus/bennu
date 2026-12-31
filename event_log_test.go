package bennu_test

import (
	"bytes"
	"fmt"
	"log/slog"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/bilus/bennu"
	"github.com/bilus/bennu/devtool"
)

// logBuffer collects the lines of a logger; the page's process writes while the test reads.
type logBuffer struct {
	mu  sync.Mutex
	out bytes.Buffer
}

func (b *logBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	n, _ := b.out.Write(p) // a bytes.Buffer returns no error
	return n, nil
}

// lines returns the written lines without their time, node and durations.
func (b *logBuffer) lines() []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	varying := regexp.MustCompile(`time=\S+ | (?:handler|render)=\S+|id=[^/ ]+`)
	return strings.Split(strings.TrimSpace(varying.ReplaceAllString(b.out.String(), "")), "\n")
}

func TestWithEventLog(t *testing.T) {
	var log logBuffer
	logger := slog.New(slog.NewTextHandler(&log, &slog.HandlerOptions{AddSource: false, Level: slog.LevelDebug, ReplaceAttr: nil}))
	srv := devServer(t, false, devtool.Enable(), bennu.WithEventLog(logger))
	conn := dial(t, srv)
	devTopic := joinDevtools(t, srv, conn, fetch(t, srv.URL+"/probe"))
	next(t, conn, devTopic)
	click(t, conn, devTopic, "Toggle")
	next(t, conn, devTopic)
	topic := joinProbe(t, srv, conn)
	next(t, conn, topic)
	send(t, conn, fmt.Sprintf(`["2","3",%q,"event",{"type":"click","event":"Warn","value":{"left":2,"password":"hunter2"}}]`, topic))
	next(t, conn, topic)
	click(t, conn, topic, "Boom")
	next(t, conn, topic)
	want := []string{
		`level=DEBUG msg=join /1 process=/probe name=/probe`,
		`level=DEBUG msg="client event" /2 process=/probe name=Warn values.left=2 values.password=[redacted]`,
		`level=ERROR msg="client event" /3 process=/probe name=Boom error="panic: boom"`,
	}
	if got := log.lines(); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("the log holds\n%s\nwant the page's events without those of devtools:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}
