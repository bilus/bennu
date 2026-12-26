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

const shopCart = `package shop

import "github.com/bilus/bennu"

type Cart struct {
	bennu.Actor

	items []string
}

func (c *Cart) Add(lv bennu.Ctx, item string, n int) (int, error) { return len(c.items), nil }
func (c *Cart) Check(bennu.Ctx) error                             { return nil }
func (c *Cart) Clear(_ bennu.Ctx)                                 { c.items = nil }
func (c *Cart) Len() int                                          { return len(c.items) }
func (c *Cart) Rename(name string) error                          { return nil }
`

func TestAnActorsHandlersAreItsExportedMethodsWithACtxFirst(t *testing.T) {
	dir := gentest.WriteModule(t, "info.test", map[string]string{"shop/cart.go": shopCart})
	actors, err := info.LoadActors(filepath.Join(dir, "shop"))
	if err != nil {
		t.Fatal(err)
	}
	if len(actors) != 1 || actors[0].Name() != "Cart" || actors[0].PackageName() != "shop" || filepath.Base(actors[0].Path()) != "cart.go" {
		t.Fatalf("LoadActors = %v; want the actor Cart of package shop in cart.go", actors)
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
		if h.IsQueued() {
			line += " queued"
		}
		found = append(found, line)
	}
	want := []string{"Add(bennu.Ctx; item string, n int) replies int", "Check(bennu.Ctx; )", "Clear(bennu.Ctx; ) queued"}
	if !slices.Equal(found, want) {
		t.Fatalf("the handlers are\n%s\nwant\n%s", strings.Join(found, "\n"), strings.Join(want, "\n"))
	}
}

func TestLoadActorsRefusesWhatTheRuntimeRefuses(t *testing.T) {
	dir := gentest.WriteModule(t, "info.test", map[string]string{"shop/cart.go": shopCart + `
func (c *Cart) Sum(lv bennu.Ctx, prices ...int) error { return nil }
func (c *Cart) Size(bennu.Ctx) int                    { return 0 }
func (c *Cart) Pair(bennu.Ctx) (int, int, error)      { return 0, 0, nil }
func (c *Cart) Key(bennu.Ctx) (string, error)         { return "", nil }
`})
	_, err := info.LoadActors(filepath.Join(dir, "shop"))
	want := strings.Join([]string{
		"shop/cart.go:17:16: the handler Sum of Cart has a variadic parameter",
		"shop/cart.go:18:16: the handler Size of Cart must return (R, error), error or nothing",
		"shop/cart.go:19:16: the handler Pair of Cart must return (R, error), error or nothing",
		"shop/cart.go:20:16: the handler Key of Cart has the name of the field Key of CartRef",
	}, "\n")
	if err == nil || generr.RelativePaths(dir, err).Error() != want {
		t.Fatalf("LoadActors = %v\nwant\n%s", err, want)
	}
}
