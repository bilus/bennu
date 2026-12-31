package emit_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/bilus/bennu/internal/generator2/emit"
	"github.com/bilus/bennu/internal/generator2/info"
	testgen "github.com/bilus/bennu/internal/test/gen"
)

func TestProxies_refReachesEachHandlerKind(t *testing.T) {
	dir := testgen.WriteModule(t, "emit.test", testgen.LoadFixtureFiles(t, "testdata/shop"))
	actors, topics, err := info.LoadActorsAndTopics(filepath.Join(dir, "shop"))
	if err != nil {
		t.Fatal(err)
	}
	outs, err := emit.Proxies(actors, topics)
	if err != nil {
		t.Fatal(err)
	}
	if len(outs) != 3 || outs[0].Path() != filepath.Join(dir, "shop", "cart_proxy.go") || outs[1].Path() != filepath.Join(dir, "shop", "idle_proxy.go") || outs[2].Path() != filepath.Join(dir, "shop", "news_proxy.go") {
		t.Fatalf("Proxies returned %d files; want shop/cart_proxy.go, shop/idle_proxy.go and shop/news_proxy.go", len(outs))
	}
	for _, o := range outs {
		if err := os.WriteFile(o.Path(), o.Text(), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	run := exec.Command("go", "run", "-mod=mod", ".")
	run.Dir = dir
	got, err := run.CombinedOutput()
	const want = "2 <nil>\nnative: call Check on emit.test/shop.Cart <n.1>: the cart <n.1> holds 2 items\n<nil>\n1 <nil>\n1m0s <nil>\ntag gift <nil>\n0s <nil>\n<nil> <n.7>\n<nil>\n<nil>\n1 <nil>\ntrue <nil>\n<nil>\n<nil>\n"
	if err != nil || string(got) != want {
		t.Fatalf("the program ended with %v and printed\n%s\nwant\n%s\nwith the proxy file\n%s", err, got, want, outs[0].Text())
	}
}
