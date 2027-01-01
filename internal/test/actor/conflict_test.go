package actor_test

import (
	"errors"
	"os/exec"
	"strings"
	"testing"

	"github.com/bilus/bennu"
	testactor "github.com/bilus/bennu/internal/test/actor"
	testgen "github.com/bilus/bennu/internal/test/gen"
	"github.com/bilus/bennu/livegen"
)

func TestSpawn_refusesOtherSignatureOfOnInit(t *testing.T) {
	dir := testgen.WriteModule(t, "init.test", testgen.LoadFixtureFiles(t, "testdata/wrongoninit"))
	build := exec.Command("go", "build", "-mod=mod", ".")
	build.Dir = dir
	out, err := build.CombinedOutput()
	// The compiler prints the constraint of Spawn between the two parts.
	for _, want := range []string{"in call to bennu.Spawn, P (type *Wrong) does not satisfy", "(wrong type for method OnInit)"} {
		if err == nil || !strings.Contains(string(out), want) {
			t.Fatalf("go build ended with %v and printed\n%s\nwant an error that holds\n%s", err, out, want)
		}
	}
}

func TestAuditor_OnActorNameConflict_isNoHandler(t *testing.T) {
	f := startApp(t)
	auditor, err := f.spawnAuditor("t1")
	if err != nil {
		t.Fatal(err)
	}
	err = livegen.Cast(f.lv, livegen.NewActorAddress[testactor.Auditor](auditor.PID, ""), "OnActorNameConflict", bennu.ActorNameConflict{Name: "t1", Loser: auditor.PID, Winner: auditor.PID})
	if !errors.Is(err, bennu.ErrBadCall) || !strings.Contains(err.Error(), "has no handler OnActorNameConflict") {
		t.Fatalf("a cast of OnActorNameConflict = %v; want the error of a missing handler", err)
	}
	if _, err := auditor.Seen(f.lv); err != nil {
		t.Fatalf("Seen after the refused cast = %v; want an auditor that still runs", err)
	}
}

func TestSpawnNamed_refusesOtherSignatureOfOnActorNameConflict(t *testing.T) {
	dir := testgen.WriteModule(t, "conflict.test", testgen.LoadFixtureFiles(t, "testdata/wrongconflict"))
	build := exec.Command("go", "build", "-mod=mod", ".")
	build.Dir = dir
	out, err := build.CombinedOutput()
	// The compiler prints the constraint of SpawnNamed between the two parts.
	for _, want := range []string{"in call to bennu.SpawnNamed, P (type *Wrong) does not satisfy", "(wrong type for method OnActorNameConflict)"} {
		if err == nil || !strings.Contains(string(out), want) {
			t.Fatalf("go build ended with %v and printed\n%s\nwant an error that holds\n%s", err, out, want)
		}
	}
}
