package stepup

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// failedPartway is lifecycle.sh's STEP_UP_PARTWAY.
const failedPartway = 4

// failedAutoLine is what step_up_failed printed for slug s on the auto path, recorded from the bash.
const failedAutoLine = "step-up failed: s stopped after its builder was closed. wait --lead tells the lead, whose exit is swarm.sh step-up --resume s once the cause is fixed; leave s alone: do not close, retry, tell or list it\n"

// failedProbe is one Failed run over a project holding s's marker and findings, with what it recorded.
type failedProbe struct {
	dir    string
	events []string
	notes  []string
	out    bytes.Buffer
}

func newFailedProbe(t *testing.T) *failedProbe {
	t.Helper()
	p := &failedProbe{dir: t.TempDir()}
	briefs := filepath.Join(p.dir, ".swarm", "briefs")
	if err := os.MkdirAll(briefs, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"s.step-up", "s.findings.md"} {
		if err := os.WriteFile(filepath.Join(briefs, f), []byte("x\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return p
}

// run is Failed over r for slug s, with what it logged, noted and printed kept on p.
func (p *failedProbe) run(t *testing.T, r FailedRun) int {
	t.Helper()
	r.ProjectDir, r.Slug, r.Partway = p.dir, "s", failedPartway
	d := FailedDeps{
		Store:  store.Files{},
		Record: func(kind, slug, outcome string) { p.events = append(p.events, kind+" "+slug+" "+outcome) },
		Note:   func(slug, why string) { p.notes = append(p.notes, slug+" "+why) },
		Out:    &p.out,
	}
	rc, err := Failed(d, r)
	if err != nil {
		t.Fatal(err)
	}
	return rc
}

// check fails t unless p logged events, noted notes and printed out.
func (p *failedProbe) check(t *testing.T, events, notes []string, out string) {
	t.Helper()
	if !slices.Equal(p.events, events) {
		t.Errorf("events = %q, want %q", p.events, events)
	}
	if !slices.Equal(p.notes, notes) {
		t.Errorf("notes = %q, want %q", p.notes, notes)
	}
	if got := p.out.String(); got != out {
		t.Errorf("stdout = %q, want %q", got, out)
	}
}

// has is whether s's briefs folder still holds name.
func (p *failedProbe) has(name string) bool {
	_, err := os.Stat(filepath.Join(p.dir, ".swarm", "briefs", name))
	return err == nil
}

// TestFailed: step_up_failed's cases, each line and status recorded from the bash (an EXIT trap over
// record_event and step_up_note stubs). Each keeps the marker and findings for step-up --resume. If
// someone logs the line again after a die, or notes a resume's conductor, its case goes red.
func TestFailed(t *testing.T) {
	cases := []struct {
		name          string
		run           FailedRun
		rc            int
		events, notes []string
		out           string
	}{
		{"ran", FailedRun{Status: 0, Closed: true}, 0, nil, nil, ""},
		{"by hand", FailedRun{Status: 3, Closed: true}, 3,
			[]string{"step-up:failed s ok (exit 3)"}, []string{"s exit 3"}, ""},
		{"auto", FailedRun{Status: 3, Closed: true, Auto: true}, failedPartway,
			[]string{"step-up:failed s ok (exit 3)"}, []string{"s exit 3"}, failedAutoLine},
		{"resume", FailedRun{Status: 1, Closed: true, Resuming: true}, 1,
			[]string{"step-up:failed s ok (exit 1)"}, nil, ""},
		{"after step_up_die", FailedRun{Status: 1, Closed: true, Logged: true, LoggedWhy: "start failed",
			Died: "step-up: s's code builder is closed, but the opus builder did not start (see above)"}, 1,
			nil, []string{"s start failed"}, ""},
		{"after a die", FailedRun{Status: 1, Closed: true, Died: "step-up: no luck \nsecond line"}, 1,
			[]string{"step-up:failed s ok (step-up: no luck)"}, []string{"s step-up: no luck"}, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p := newFailedProbe(t)
			if rc := p.run(t, c.run); rc != c.rc {
				t.Errorf("status = %d, want %d", rc, c.rc)
			}
			p.check(t, c.events, c.notes, c.out)
			if !p.has("s.step-up") || !p.has("s.findings.md") {
				t.Error("the marker or findings went; they stay for step-up --resume")
			}
		})
	}
}

// TestFailedPaneKept: one that stopped inside the close with the pane still open is a refusal, on the
// auto path too: its marker and findings go, nothing is logged, noted or said, and its status is kept,
// not PARTWAY. A second run, with both already gone, is no error. If someone leaves the marker, or
// logs the line, this goes red.
func TestFailedPaneKept(t *testing.T) {
	p := newFailedProbe(t)
	for range 2 {
		if rc := p.run(t, FailedRun{Status: 1, PaneKept: true, Auto: true}); rc != 1 {
			t.Errorf("status = %d, want 1", rc)
		}
	}
	p.check(t, nil, nil, "")
	if p.has("s.step-up") || p.has("s.findings.md") {
		t.Error("the marker or findings is left after a refusal")
	}
}

// TestFailedTermStop: a TERM stop, as stopContext's cause names it, is status 143: logged and noted as
// `exit 143`, kept by hand and PARTWAY on the auto path, as the bash's trap exited 143.
func TestFailedTermStop(t *testing.T) {
	rc, ok := FailedStatus(errors.New("SIGTERM"))
	if !ok || rc != 143 {
		t.Fatalf("FailedStatus(SIGTERM) = %d, %v, want 143, true", rc, ok)
	}
	p := newFailedProbe(t)
	if got := p.run(t, FailedRun{Status: rc, Closed: true}); got != 143 {
		t.Errorf("by hand: status = %d, want 143", got)
	}
	p.check(t, []string{"step-up:failed s ok (exit 143)"}, []string{"s exit 143"}, "")
	p = newFailedProbe(t)
	if got := p.run(t, FailedRun{Status: rc, Closed: true, Auto: true}); got != failedPartway {
		t.Errorf("auto: status = %d, want %d", got, failedPartway)
	}
	p.check(t, []string{"step-up:failed s ok (exit 143)"}, []string{"s exit 143"}, failedAutoLine)
}

// TestFailedStatus: HUP and INT are 129 and 130, and a cause that is no stop is none.
func TestFailedStatus(t *testing.T) {
	for name, want := range map[string]int{"SIGHUP": 129, "SIGINT": 130} {
		if rc, ok := FailedStatus(errors.New(name)); !ok || rc != want {
			t.Errorf("FailedStatus(%s) = %d, %v, want %d, true", name, rc, ok, want)
		}
	}
	for _, cause := range []error{nil, errors.New("context canceled")} {
		if _, ok := FailedStatus(cause); ok {
			t.Errorf("FailedStatus(%v) is a stop", cause)
		}
	}
}
