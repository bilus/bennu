package info_test

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/bilus/bennu/internal/generator2/info"
	"github.com/bilus/bennu/internal/generator2/internal/generr"
	"github.com/bilus/bennu/internal/gentest"
)

func TestLoadActorsAndTopics_actorHandlers(t *testing.T) {
	dir := gentest.WriteModule(t, "info.test", gentest.LoadFixtureFiles(t, "testdata/cart"))
	actors, _, err := info.LoadActorsAndTopics(filepath.Join(dir, "shop"))
	if err != nil {
		t.Fatal(err)
	}
	if len(actors) != 1 || actors[0].Name() != "Cart" || actors[0].PackageName() != "shop" || filepath.Base(actors[0].Path()) != "cart.go" {
		t.Fatalf("LoadActorsAndTopics = %v; want the actor Cart of package shop in cart.go", actors)
	}
	var found []string
	for _, h := range actors[0].Handlers() {
		args := make([]string, 0, len(h.Args()))
		for _, a := range h.Args() {
			args = append(args, a.String())
		}
		line := h.Name() + "(" + h.Ctx().Type().String() + "; " + strings.Join(args, ", ") + ")"
		if reply, ok := h.Reply(); ok {
			line += " replies " + reply.String()
		}
		if cast, ok := h.CastName(); ok {
			line += " and " + cast
		}
		found = append(found, line)
	}
	want := []string{"Add(bennu.Ctx; item string, n int) replies int", "Check(bennu.Ctx; )", "Clear(bennu.Ctx; ) and CastClear"}
	if !slices.Equal(found, want) {
		t.Fatalf("the handlers are\n%s\nwant\n%s", strings.Join(found, "\n"), strings.Join(want, "\n"))
	}
}

func TestLoadActorsAndTopics_errorOnInvalidHandler(t *testing.T) {
	dir := gentest.WriteModule(t, "info.test", gentest.LoadFixtureFiles(t, "testdata/refused"))
	_, _, err := info.LoadActorsAndTopics(filepath.Join(dir, "shop"))
	want := strings.Join([]string{
		"shop/cart.go:17:16: the handler Sum of Cart has a variadic parameter",
		"shop/cart.go:18:16: the handler Size of Cart must return (R, error), error or nothing",
		"shop/cart.go:19:16: the handler Pair of Cart must return (R, error), error or nothing",
		"shop/cart.go:20:16: the PID method of Cart conflicts with the generated field of CartRef",
		"shop/cart.go:21:16: the handler CastClear of Cart conflicts with the method that CartRef generates for Clear",
		"shop/cart.go:22:16: the handler RefersTo of Cart conflicts with the generated method of CartRef",
		"shop/cart.go:23:16: the Ref method of Cart conflicts with the generated method of that name",
	}, "\n")
	if err == nil || generr.RelativePaths(dir, err).Error() != want {
		t.Fatalf("LoadActorsAndTopics = %v\nwant\n%s", err, want)
	}
}

func TestLoadActorsAndTopics_topicHandlers(t *testing.T) {
	dir := gentest.WriteModule(t, "info.test", gentest.LoadFixtureFiles(t, "testdata/news"))
	_, topics, err := info.LoadActorsAndTopics(filepath.Join(dir, "shop"))
	if err != nil {
		t.Fatal(err)
	}
	if len(topics) != 1 || topics[0].Name() != "News" || topics[0].PackageName() != "shop" || filepath.Base(topics[0].Path()) != "news.go" {
		t.Fatalf("LoadActorsAndTopics = %v; want the topic News of package shop in news.go", topics)
	}
	handlers := topics[0].Handlers()
	if len(handlers) != 1 || handlers[0].Name() != "Added" || len(handlers[0].Args()) != 2 || handlers[0].Args()[1].String() != "n int" {
		t.Fatalf("the handlers are %v; want Added(item string, n int) alone", handlers)
	}
}

func TestLoadActorsAndTopics_errorOnTopicWithoutType(t *testing.T) {
	dir := gentest.WriteModule(t, "info.test", gentest.LoadFixtureFiles(t, "testdata/refusedtopic"))
	_, _, err := info.LoadActorsAndTopics(filepath.Join(dir, "shop"))
	want := strings.Join([]string{
		"shop/news.go:7:2: topic method Total has a result",
		"shop/news.go:8:2: topic method Sum has a variadic parameter",
		"shop/news.go:9:2: topic method Name has the name of a member of NewsTopic",
		"shop/news.go:10:2: topic method Subscribe has the name of a member of NewsTopic",
		"shop/news.go:13:6: the topic Quiet has no method with a Ctx first",
	}, "\n")
	if err == nil || generr.RelativePaths(dir, err).Error() != want {
		t.Fatalf("LoadActorsAndTopics = %v\nwant\n%s", err, want)
	}
}
