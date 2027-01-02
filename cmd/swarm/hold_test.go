package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/leadfile"
)

// If swarm.sh hold logs a hold it refused, exits with another code for one, or logs a conductor's, a
// lead's or a release's line with another outcome, this goes red. Story r is ready, b blocked, c
// ready with its PR closed unmerged, and h under a lead hold.
func TestHoldPublicLogsOnlyWhatItTook(t *testing.T) {
	const why = "touches docs/x.md with #432"
	for _, tc := range []struct {
		name string
		args []string
		code int
		want string // the hold line it logs, target and outcome; "" for none
	}{
		{"a conductor's hold", []string{"r", "touches docs/x.md", "with #432"}, 0, "r ok (" + why + ")"},
		{"a story not on the board", []string{"gone", why}, 1, ""},
		{"a blocked story", []string{"b", why}, 1, ""},
		{"no reason", []string{"r", "  "}, 1, ""},
		{"a story whose PR was closed unmerged", []string{"c", why}, 1, ""},
		{"a lead hold", []string{"--lead", "r", "waits for the epic"}, 0, "r lead (waits for the epic)"},
		{"a lead hold on a bad slug", []string{"--lead", "../r", why}, 3, ""},
		{"a lead hold on a story not on the board", []string{"--lead", "gone", why}, 3, ""},
		{"a lead hold with a blank why", []string{"--lead", "r", "  "}, 3, ""},
		{"a release", []string{"--release", "h"}, 0, "h released"},
		{"a release of a story not held", []string{"--release", "r"}, 4, ""},
		{"a release of two stories", []string{"--release", "h", "r"}, 1, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			proj := t.TempDir()
			for slug, status := range map[string]string{"r": "ready", "b": "blocked", "c": "ready", "h": "ready"} {
				holdTestWrite(t, proj+"/docs/stories/"+slug+".md", "---\nstatus: "+status+"\nkind: code\n---\n# "+slug+"\n")
			}
			log := proj + "/.swarm/events.tsv"
			before := "2026-10-24T00:00:00Z\treconcile\tc\t-\tok (reopened)\n2026-10-24T00:00:00Z\thold\th\t-\tlead (the design)\n"
			holdTestWrite(t, log, before)
			var out, errs bytes.Buffer
			code := holdPublicCmd(&call{args: tc.args, stdout: &out, stderr: &errs, store: store.Files{},
				frame: frame{home: t.TempDir(), project: proj, board: proj + "/docs", eventsLog: log}})
			if code != tc.code || (errs.Len() != 0) != (tc.code != 0) {
				t.Errorf("hold %q exited %d, stdout %q, stderr %q; want %d, and a line on stderr only for a refusal", tc.args, code, out.String(), errs.String(), tc.code)
			}
			data, err := os.ReadFile(log)
			if err != nil {
				t.Fatal(err)
			}
			added, kept := strings.CutPrefix(string(data), before)
			got := ""
			if cols := strings.Split(strings.TrimSuffix(added, "\n"), "\t"); len(cols) == 5 && cols[1] == "hold" {
				outcome, _, _ := strings.Cut(cols[4], " ~~ ")
				got = cols[2] + " " + outcome
			}
			if !kept || got != tc.want || (tc.want == "") != (added == "") {
				t.Errorf("hold %q logged %q; want one hold line %q", tc.args, added, tc.want)
			}
		})
	}
}

// If hold --lead takes an epic with a story, one that is not active or a slug with no file, logs a line for
// one it refused, or refuses an active epic with no story, this goes red. So does one that reads a slug a
// story and an epic share as the epic's.
func TestHoldEpicLogsOnlyWhatItTook(t *testing.T) {
	epic := func(status string) string { return "---\nstatus: " + status + "\n---\n# e\n" }
	story := func(front string) string { return "---\nstatus: blocked\n" + front + "---\n# s\n" }
	for _, tc := range []struct {
		name  string
		files map[string]string // under the board
		code  int
		says  string
	}{
		{"an active epic with no story", map[string]string{"epics/e.md": epic("active")}, 0, "next offers no plan of this epic until"},
		{"one with a story", map[string]string{"epics/e.md": epic("active"), "stories/s.md": story("kind: code\nepic: e\n")}, holdFailed, "hold its stories instead"},
		{"one with only an after: story", map[string]string{"epics/e.md": epic("active"), "stories/s.md": story("kind: lead\nepic: e\nafter: [e]\n")}, holdFailed, "hold its stories instead"},
		{"a draft", map[string]string{"epics/e.md": epic("draft")}, holdFailed, "epic e is not active (its status: is 'draft')"},
		{"a later one", map[string]string{"epics/e.md": epic("later")}, holdFailed, "epic e is not active (its status: is 'later')"},
		{"no file", nil, holdFailed, "e is not a story or an epic on the board"},
		{"a slug a story has too", map[string]string{"epics/e.md": epic("draft"), "stories/e.md": story("kind: code\n")}, 0, "no conductor starts it"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			proj := t.TempDir()
			for p, text := range tc.files {
				holdTestWrite(t, proj+"/docs/"+p, text)
			}
			log := proj + "/.swarm/events.tsv"
			holdTestWrite(t, log, "")
			var out, errs bytes.Buffer
			code := holdPublicCmd(&call{args: []string{"--lead", "e", "the", "user's answer"}, stdout: &out, stderr: &errs, store: store.Files{},
				frame: frame{home: t.TempDir(), project: proj, board: proj + "/docs", eventsLog: log}})
			if said := out.String() + errs.String(); code != tc.code || !strings.Contains(said, tc.says) {
				t.Errorf("exited %d and said %q; want %d and %q", code, said, tc.code, tc.says)
			}
			data, err := os.ReadFile(log)
			if err != nil {
				t.Fatal(err)
			}
			if got := strings.Contains(string(data), "\thold\te\t-\tlead (the user's answer)"); got != (tc.code == 0) || !got && len(data) != 0 {
				t.Errorf("logged %q; want a hold line only for a hold it took", data)
			}
		})
	}
}

// If next, run as the command, still gives a held epic's plan-epic step or idle line, gives no lead-hold:
// line for it, hides the next epic with it, calls a board with a held epic alone done, or keeps the hold
// after its release, this goes red. So does a Stop hook that blocks the lead on the held epic, be it by the
// step it kept just before the hold, or that no longer blocks with no hold.
func TestHoldEpicNextAndStopHook(t *testing.T) {
	nextStepEnv(t)
	active := nextStepItem("status: active")
	f := nextStepProject(t, "", map[string]string{"docs/epics/e1.md": active, "docs/epics/e2.md": active}, false, "")
	nextTestWrite(t, f.root+"/plugin/.claude-plugin/plugin.json", `{"version": "9.9.9"}`)
	closeTestWrite(t, f.root+"/plugin/bin/swarm.sh", "#!/bin/sh\n"+envHome+"='"+f.root+"/plugin' exec '"+os.Args[0]+"' \"$@\"\n")
	// A board newer than the kept step makes the hook read the step again, whatever the hold did.
	for _, p := range []string{"epics/e1.md", "epics/e2.md", "stories/README.md", "epics", "stories"} {
		leadStopAge(t, f.proj+"/docs/"+p, leadStopOld)
	}
	settings, err := filepath.Abs("../../bin/settings")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(settings, f.root+"/plugin/bin/settings"); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", f.root+"/home")
	t.Setenv("HERDR_PANE_ID", "")
	t.Setenv("SWARM_FORBID_PROJECT", "")

	next := func() string {
		t.Helper()
		var out, errs bytes.Buffer
		if code := nextCmd(f.call(&out, &errs)); code != 0 {
			t.Fatalf("next exited %d: %s", code, errs.String())
		}
		return out.String()
	}
	hold := func(args ...string) {
		t.Helper()
		var out, errs bytes.Buffer
		c := f.call(&out, &errs)
		c.args = args
		if code := holdPublicCmd(c); code != 0 {
			t.Fatalf("hold %q exited %d: %s", args, code, errs.String())
		}
	}
	stop := func() string {
		t.Helper()
		var out bytes.Buffer
		fx := &leadStopFx{agents: `{"result": {"agents": []}}`}
		h := leadStopHerdr{fx: fx}
		env := map[string]string{leadStopHerdrEnv: leadStopHerdrOn, hookLeadProjectDirEnv: f.proj, hookLeadHomeEnv: f.root + "/home", leadfile.EnvPid: ""}
		code := leadStop(&call{args: []string{f.root + "/plugin", f.proj}, stdin: strings.NewReader(leadStopStop), stdout: &out, stderr: io.Discard, store: store.Files{}},
			leadStopDeps{store: store.Files{}, repo: leadStopGit{fx}, agents: h, herdr: h, getenv: func(name string) string { return env[name] }})
		if code != 0 {
			t.Fatalf("the Stop hook exited %d", code)
		}
		return out.String()
	}
	check := func(when, out string, has, lacks []string) {
		t.Helper()
		for _, s := range has {
			if !strings.Contains("\n"+out, s) {
				t.Errorf("%s: next printed %q; want %q in it", when, out, s)
			}
		}
		for _, s := range lacks {
			if strings.Contains("\n"+out, s) {
				t.Errorf("%s: next printed %q; want no %q", when, out, s)
			}
		}
	}
	const (
		idle1, idle2 = "\nidle: epic e1 has no plan running", "\nidle: epic e2 has no plan running"
		held1        = "\nlead-hold: e1 (the user's answer): no plan of this epic starts"
	)

	check("no hold", next(), []string{"\nplan-epic e1\n", idle2}, []string{"lead-hold:"})
	if got := stop(); got != leadStopBlock("plan-epic e1") {
		t.Errorf("no hold: the Stop hook printed %q; want its block on e1's plan", got)
	}
	hold("--lead", "e1", "the user's answer")
	check("e1 held", next(), []string{"\nplan-epic e2\n", held1}, []string{"plan-epic e1", idle1})
	if got := stop(); got != leadStopBlock("plan-epic e2") {
		t.Errorf("e1 held: the Stop hook printed %q; want its block on e2's plan", got)
	}
	hold("--lead", "e2", "the other answer")
	check("both held", next(), []string{"\ngate\n", "\n  held epic: e1, ", "\n  held epic: e2, ", held1, "\nlead-hold: e2 (the other answer): "},
		[]string{"plan-epic", idle1, idle2, "\ndone\n"})
	if got := stop(); got != "" {
		t.Errorf("both held: the Stop hook printed %q; want it to let the turn end", got)
	}
	// The hook lets a turn end on a step it could not read too, so its verdict must name the gate.
	if log, err := os.ReadFile(f.proj + "/.swarm/events.tsv"); err != nil || !strings.Contains(string(log), "\tlead-stop\tgate\t-\tallowed") {
		t.Errorf("both held: events.tsv %q, error %v; want the stop allowed on the gate step", log, err)
	}
	hold("--release", "e1")
	check("e1 released", next(), []string{"\nplan-epic e1\n"}, []string{held1})
	if got := stop(); got != leadStopBlock("plan-epic e1") {
		t.Errorf("e1 released: the Stop hook printed %q; want its block on e1's plan", got)
	}
}

func holdTestWrite(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}
