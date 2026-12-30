package actortest_test

import (
	"os/exec"
	"strings"
	"testing"

	"github.com/bilus/bennu/internal/gentest"
)

func TestSpawnNamed_refusesOtherSignatureOfOnActorNameConflict(t *testing.T) {
	dir := gentest.WriteModule(t, "conflict.test", gentest.LoadFixtureFiles(t, "testdata/wrongconflict"))
	build := exec.Command("go", "build", "-mod=mod", ".")
	build.Dir = dir
	out, err := build.CombinedOutput()
	const want = "*Wrong does not satisfy actor.ConflictHandler[Wrong] (wrong type for method OnActorNameConflict)"
	if err == nil || !strings.Contains(string(out), want) {
		t.Fatalf("go build ended with %v and printed\n%s\nwant an error that holds\n%s", err, out, want)
	}
}
