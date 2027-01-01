package bennu_test

import (
	"bytes"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/bilus/bennu"
	"github.com/bilus/bennu/devtool"
	"github.com/bilus/bennu/livegen"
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
	readFrame(t, conn, devTopic)
	click(t, conn, devTopic, "Toggle")
	readFrame(t, conn, devTopic)
	topic := joinProbe(t, srv, conn)
	readFrame(t, conn, topic)
	send(t, conn, fmt.Sprintf(`["2","3",%q,"event",{"type":"click","event":"Warn","value":{"left":2,"password":"hunter2"}}]`, topic))
	readFrame(t, conn, topic)
	click(t, conn, topic, "Boom")
	readFrame(t, conn, topic)
	want := []string{
		`level=DEBUG msg=join /1 process=/probe name=/probe`,
		`level=DEBUG msg="client event" /2 process=/probe name=Warn values.left=2 values.password=[redacted]`,
		`level=ERROR msg="client event" /3 process=/probe name=Boom error="panic: boom"`,
	}
	if got := log.lines(); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("the log holds\n%s\nwant the page's events without those of devtools:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestWithEventLog_actorCallNamesItsCause(t *testing.T) {
	var log logBuffer
	logger := slog.New(slog.NewTextHandler(&log, &slog.HandlerOptions{AddSource: false, Level: slog.LevelDebug, ReplaceAttr: nil}))
	app := newApp(t, bennu.WithEventLog(logger))
	home := spawnVisits(t, app.Ctx(t.Context()), "home")
	mux := http.NewServeMux()
	mux.Handle(app.Handler("/visit", renderVisitPage, func(bennu.Params) (*visitPage, error) { return &visitPage{label: "", home: home}, nil }))
	mux.Handle(app.Socket())
	srv := httptest.NewServer(mux)
	defer srv.Close()
	_, body := get(t, srv.URL+"/visit")
	join(t, srv.URL+"/visit", body, "home 3, home 4")

	const visits = "process=github.com/bilus/bennu_test.visits name=Next"
	// NOTE: OnMount and the render call the actor once each, first for the HTTP response and then for the join.
	want := []string{
		`level=DEBUG msg=call /1 ` + visits + ` reply="home 1"`,
		`level=DEBUG msg=call /2 ` + visits + ` reply="home 2"`,
		`level=DEBUG msg=call /3 cause=NODE.2/1 origin=NODE.2/1 ` + visits + ` reply="home 3"`,
		`level=DEBUG msg=call /4 cause=NODE.2/1 origin=NODE.2/1 ` + visits + ` reply="home 4"`,
		`level=DEBUG msg=join /1 process=/visit name=/visit`,
	}
	got := regexp.MustCompile(`=[a-zA-Z0-9]+\.2/1`).ReplaceAllString(strings.Join(log.lines(), "\n"), "=NODE.2/1")
	if got != strings.Join(want, "\n") {
		t.Fatalf("the log holds\n%s\nwant\n%s", got, strings.Join(want, "\n"))
	}
}

// parcel counts how often the event log formats it.
type parcel struct{ formatted *atomic.Int32 }

func (p parcel) LogValue() slog.Value {
	p.formatted.Add(1)
	return slog.StringValue("a parcel")
}

// depot is an actor that accepts parcels while it is open.
type depot struct {
	bennu.Actor

	open bool
}

// depotRef and Ref stand in for the generated proxy file.
type depotRef struct {
	PID  bennu.PID
	Name string
}

func (d *depot) Ref() depotRef { return depotRef{PID: d.PID(), Name: ""} }

func (d *depot) Accept(_ bennu.Ctx, p parcel) (parcel, error) {
	if !d.open {
		return p, errors.New("the depot is closed")
	}
	return p, nil
}

func TestWithEventLog_formatsOnlyLoggedEvents(t *testing.T) {
	for name, tt := range map[string]struct {
		open      bool
		formatted bool
		want      string
	}{
		"success below the level": {open: true, formatted: false, want: ""},
		"failure":                 {open: false, formatted: true, want: `args="[a parcel]"`},
	} {
		t.Run(name, func(t *testing.T) {
			var log logBuffer
			logger := slog.New(slog.NewTextHandler(&log, &slog.HandlerOptions{AddSource: false, Level: slog.LevelInfo, ReplaceAttr: nil}))
			lv := newApp(t, bennu.WithEventLog(logger)).Ctx(t.Context())
			ref, err := bennu.Spawn(lv, func() (*depot, error) { return &depot{Actor: bennu.Actor{}, open: tt.open}, nil })
			if err != nil {
				t.Fatal(err)
			}
			p := parcel{formatted: new(atomic.Int32)}
			if _, err := livegen.Call[parcel](lv, livegen.NewActorAddress[depot](ref.PID, ref.Name), "Accept", p); (err == nil) != tt.open {
				t.Fatalf("Accept = %v; want an error only from a closed depot", err)
			}
			got := strings.Join(log.lines(), "\n")
			if n := p.formatted.Load(); (n > 0) != tt.formatted || !strings.Contains(got, tt.want) || (tt.want == "" && got != "") {
				t.Fatalf("bennu formatted the parcel %d times and logged %q; want formatted %t and a log with %q", n, got, tt.formatted, tt.want)
			}
		})
	}
}
