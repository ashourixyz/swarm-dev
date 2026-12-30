package main

import (
	"io"
	"os"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/next"
)

// nextFinishedTestStep is the step next prints first for fx's board. The release arm is left out, as fx's
// origin is no repo a test may read.
func nextFinishedTestStep(t *testing.T, fx nextArmsFx) string {
	t.Helper()
	c := &call{stdin: strings.NewReader(""), stdout: io.Discard, stderr: io.Discard, store: store.Files{},
		frame: frame{project: fx.proj, board: fx.proj + "/docs", boardInRepo: true, agentKinds: "code docs chore", agentNameMax: "32",
			env: statusArmsFrameEnv(fx), eventsLog: fx.proj + "/.swarm/events.tsv"}}
	w, err := newNextWire(c, nextMode{snap: true})
	if err != nil {
		t.Fatal(err)
	}
	defer w.close(false)
	d := w.stepDeps()
	d.Release = func() ([]string, string, error) { return nil, "", nil }
	res, err := next.Step(d)
	if err != nil || len(res.Lines) == 0 {
		t.Fatalf("next's step: %q, %v; want a line", res.Lines, err)
	}
	return res.Lines[0]
}

// If next stops handing the project's events.tsv to finished.Rows, or reads an outcome with a k=v tail as
// another outcome, the epic whose story reconcile finished is planned again: this goes red. Both stories
// left the board in a bookkeeping commit, so events.tsv alone tells them apart. A built epic goes to
// conduct until its conductor has reported, and an unbuilt one to planning.
func TestNextFinishedReadsTheEvents(t *testing.T) {
	fx := nextArmsSetup(t)
	for name, v := range map[string]string{"PATH": fx.root + "/bin:" + os.Getenv("PATH"), "NEXT_ARMS_ROOT": fx.root, nextEnvHerdr: ""} {
		t.Setenv(name, v)
	}
	commit := func(subject string) {
		t.Helper()
		nextArmsRun(t, fx, "git", "add", "-A", "docs")
		nextArmsRun(t, fx, "git", "-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false", "commit", "-q", "-m", subject)
	}
	nextArmsWrite(t, fx.proj+"/docs/stories/README.md", "# Stories\n") // the folder outlives its stories
	for epic, slug := range map[string]string{"built": "s-built", "unbuilt": "s-unbuilt"} {
		nextArmsWrite(t, fx.proj+"/docs/epics/"+epic+".md", "---\nstatus: active\n---\n\n# "+epic+"\n")
		nextArmsWrite(t, fx.proj+"/docs/stories/"+slug+".md", "---\nstatus: ready\nkind: code\nepic: "+epic+"\n---\n\n# "+slug+"\n")
	}
	commit("board")
	for _, slug := range []string{"s-built", "s-unbuilt"} {
		if err := os.Remove(fx.proj + "/docs/stories/" + slug + ".md"); err != nil {
			t.Fatal(err)
		}
	}
	commit("board: tidy")
	nextArmsEvent(t, fx, "reconcile", "s-built", "ok (finished by its PR) ~~ k=v")
	nextArmsEvent(t, fx, "finish", "s-unbuilt", "failed (exit 1) ~~ k=v")
	if got := nextFinishedTestStep(t, fx); got != "conduct built" {
		t.Errorf("next's step = %q, want conduct built", got)
	}
	nextArmsWrite(t, fx.proj+"/.swarm/conduct-built.report.md", "")
	if got := nextFinishedTestStep(t, fx); got != "plan-epic unbuilt" {
		t.Errorf("with built's conductor report in, next's step = %q, want plan-epic unbuilt", got)
	}
}
