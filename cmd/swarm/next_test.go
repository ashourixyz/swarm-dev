package main

// These tests cover next.go's own wiring: the board snapshot every reader reads through, the readers
// the step is handed, one board for each kind of step, and the report cache's setting. They cover the
// plan-unasked entry too, whose record next reads. moved_wait_test.go drives
// next as swarm.sh runs it.

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/leadfile"
	"github.com/redscaresu/swarm-dev/internal/next"
	"github.com/redscaresu/swarm-dev/internal/reportwindow"
)

// nextTestWrite writes body to path, making its folder.
func nextTestWrite(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// If next read a board file as it is when a reader asks, not as the snapshot took it at the run's
// start, an edit made during the run (another swarm.sh's board write) would show halfway through one
// next, and the step and the lines after it would read two boards: this goes red. A file the snapshot
// did not take reads as it is now, and one it took that is gone reads as gone. A state file reads as
// it was when the run began, there or not, for its stat and its test too, as the state reader stats it.
func TestNextSnapReadsTheBoardAsItWas(t *testing.T) {
	root := t.TempDir()
	board, project := filepath.Join(root, "proj", "docs"), filepath.Join(root, "proj")
	story := filepath.Join(board, "stories", "a.md")
	state := filepath.Join(project, ".swarm", "board-state", "stories", "a")
	epic := filepath.Join(board, "epics", "e.md")
	nextTestWrite(t, story, "---\nstatus: ready\n---\n")
	nextTestWrite(t, state, "status: review\n")
	nextTestWrite(t, epic, "---\nstatus: active\n---\n")
	gone := filepath.Join(project, ".swarm", "board-state", "epics", "e")
	snap := nextTakeSnap(store.Files{}, board, project)
	nextTestWrite(t, gone, "status: done\n") // a state file another swarm.sh writes during the run
	if _, err := snap.Stat(gone); !errors.Is(err, os.ErrNotExist) || snap.IsFile(gone) {
		t.Errorf("a state file written after the snapshot: Stat %v, IsFile %v; want not there", err, snap.IsFile(gone))
	}
	if err := os.Remove(state); err != nil {
		t.Fatal(err)
	}
	if fi, err := snap.Stat(state); err != nil || !fi.Mode().IsRegular() || !snap.IsFile(state) {
		t.Errorf("a state file removed after the snapshot: Stat %v, %v; want the file the run began with", fi, err)
	}
	if err := os.Remove(epic); err != nil {
		t.Fatal(err)
	}
	if got, err := snap.ReadFile(epic); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("an epic file deleted after the snapshot reads %q, %v; want gone, as board_snap_read leaves it", got, err)
	}
	nextTestWrite(t, epic, "---\nstatus: active\n---\n")
	nextTestWrite(t, story, "---\nstatus: done\n---\n")
	nextTestWrite(t, state, "status: done\n")
	nextTestWrite(t, epic, "---\nstatus: later\n---\n")
	later := filepath.Join(board, "stories", "b.md")
	nextTestWrite(t, later, "---\nstatus: blocked\n---\n")
	for path, want := range map[string]string{
		story: "---\nstatus: ready\n---\n", state: "status: review\n", epic: "---\nstatus: active\n---\n",
		later: "---\nstatus: blocked\n---\n",
	} {
		got, err := snap.ReadFile(path)
		if err != nil || string(got) != want {
			t.Errorf("ReadFile(%s) = %q, %v; want %q", path, got, err, want)
		}
	}
}

// If the report cache's setting were read another way than bash's REPORT_CACHE_SECONDS (90 unless a
// whole number, 0 off), next would keep answers bash would not, or read every repo again where bash
// kept one: this goes red.
func TestNextReportCacheSetting(t *testing.T) {
	w := &nextWire{c: &call{frame: frame{project: "/p"}}}
	for _, c := range []struct {
		value, age string
		on         bool
	}{
		{"", "90", true}, {"x", "90", true}, {"2.5", "90", true}, {"15", "15", true}, {"0", "0", false}, {"00", "0", false},
	} {
		t.Setenv(nextCacheEnv, c.value)
		dir, age, on := w.reportCache()
		if age != c.age || on != c.on || (on && dir != "/p"+nextCacheDir) {
			t.Errorf("SWARM_REPORT_CACHE_SECONDS=%q: %q %q %v; want age %q on %v", c.value, dir, age, on, c.age, c.on)
		}
	}
}

// If a whole queued read the deadline cut left the count conduct_ready's cut check reads as it was, or were
// not named in the skip file, a conductor could start on a read that hid a stopped one: this goes red. The pane and claude reads a start
// rests on are next_agents_test.go's.
func TestNextFailedReadsMoveTheCuts(t *testing.T) {
	skip := filepath.Join(t.TempDir(), "skip")
	w := nextGreenWire(skip)
	if n, err := w.cuts(); err != nil || n != 0 {
		t.Fatalf("cuts before = %d, %v; want 0", n, err)
	}
	w.window.End = nextBoardPast
	w.conductorsQueued()
	if n, err := w.cuts(); err != nil || n != 2 {
		t.Errorf("cuts after a cut queued read = %d, %v; want 2 (its name, and the failed read)", n, err)
	}
	if got, err := os.ReadFile(skip); err != nil || string(got) != "queued: lines\n" {
		t.Errorf("skip file = %q, %v; want the cut read named", got, err)
	}
}

// reportwindowFor is a report window far from its deadline whose skip file is skip.
func reportwindowFor(skip string) reportwindow.Window {
	return reportwindow.Window{Seconds: 30, End: "9999999999.000", SkipFile: skip}
}

// If an HLD whose grants: line fails to parse still granted the merge it names, a story under it
// would stay a review agent's to merge under merge = human, where granted_merge granted nothing and
// left it to the user: this goes red. A grants: line that parses grants merge.
func TestNextGrantsThatFailGrantNothing(t *testing.T) {
	for _, c := range []struct {
		grants string
		want   bool
	}{{"[merge, bogus]", false}, {"[merge]", true}} {
		root := t.TempDir()
		nextTestWrite(t, filepath.Join(root, "docs", "hld", "h.md"), "---\nstatus: agreed\ngrants: "+c.grants+"\n---\n\n# h\n")
		nextTestWrite(t, filepath.Join(root, "docs", "epics", "e.md"), "---\nstatus: active\nhld: h\n---\n\n# e\n")
		nextTestWrite(t, filepath.Join(root, "docs", "stories", "s.md"), "---\nstatus: review\nkind: code\nepic: e\n---\n\n# s\n")
		c0 := &call{stdin: strings.NewReader(""), stdout: io.Discard, stderr: io.Discard, store: store.Files{},
			frame: frame{project: root, board: filepath.Join(root, "docs")}}
		w, err := newNextWire(c0, nextMode{})
		if err != nil {
			t.Fatal(err)
		}
		got, err := w.holds().NoAgentGranted("s")
		if got != c.want || (c.want && err != nil) {
			t.Errorf("grants: %s: granted %v (%v); want %v", c.grants, got, err, c.want)
		}
	}
}

// If next or _step read origin's tags through anything but the real git in the project, or the stage
// step and the release arm each read them on their own, a tag only this clone has could open a stage
// or name a release that merge --release refuses, and one run could ask origin twice: this goes red.
// The wire is built as nextCmd builds it (its window started after the wire) and as nextStepWork does
// (no window): both hand the stage step and the release arm one read, over git.Repo in the project,
// kept in the real store, bounded by the report's deadline under next and by none of its own under
// _step.
func TestNextOriginTagsWiring(t *testing.T) {
	t.Setenv(nextEnvSeconds, "240")
	for _, tc := range []struct {
		name   string
		window bool
	}{{"next", true}, {"_step", false}} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			c0 := &call{stdin: strings.NewReader(""), stdout: io.Discard, stderr: io.Discard, store: store.Files{},
				frame: frame{project: root, board: filepath.Join(root, "docs"), boardInRepo: true}}
			w, err := newNextWire(c0, nextMode{snap: true})
			if err != nil {
				t.Fatal(err)
			}
			defer w.close(false)
			if tc.window {
				w.startWindow(false)
			}
			st, rd := w.stage().Tags, w.releaseDeps(nil).Tags
			if st == nil || st != rd {
				t.Fatalf("the stage step reads %p and the release arm %p, want one read for both", st, rd)
			}
			if _, real := st.Repo.(git.Repo); !real || st.ProjectDir != root || st.Store != iface.Store(w.base) || st.Clock == nil {
				t.Errorf("the read runs %T in %q over store %T (the real one: %v), want git.Repo in %q over the real store with a clock",
					st.Repo, st.ProjectDir, st.Store, st.Store == iface.Store(w.base), root)
			}
			if end, _ := releaseReadsDeadline(w.window.End); tc.window != !st.End.IsZero() || tc.window && !st.End.Equal(end) {
				t.Errorf("the read's deadline is %v, want the report's (%q) under next and none under _step", st.End, w.window.End)
			}
		})
	}
}

// If next's step stops reading the lead's holds from events.tsv, the held case names story s, and if it
// misses the release, the released case names none: either way this goes red. So does next with no
// lead-hold: line for s while the hold stands, or with one after its release.
func TestNextStepLeadHold(t *testing.T) {
	held := "2026-12-14T09:00:00Z\thold\ts\tlead\tlead (the user's call)\n"
	for _, tc := range []struct{ name, events, want, line string }{
		{"held", held, "gate", "lead-hold: s (the user's call): "},
		{"released", held + "2026-12-14T10:00:00Z\thold\ts\tlead\treleased\n", "story s", ""},
	} {
		root := t.TempDir()
		nextTestWrite(t, filepath.Join(root, "docs", "stories", "s.md"), "---\nstatus: ready\nkind: code\n---\n\n# s\n")
		nextTestWrite(t, filepath.Join(root, ".swarm", "events.tsv"), tc.events)
		c := &call{stdin: strings.NewReader(""), stdout: io.Discard, stderr: io.Discard, store: store.Files{},
			frame: frame{project: root, board: filepath.Join(root, "docs"), agentKinds: "code docs chore",
				eventsLog: filepath.Join(root, ".swarm", "events.tsv")}}
		w, err := newNextWire(c, nextMode{})
		if err != nil {
			t.Fatal(err)
		}
		d := w.stepDeps()
		d.Release = func() ([]string, string, error) { return nil, "", nil } // the temp folder has no origin
		res, err := next.Step(d)
		if err != nil || len(res.Lines) == 0 || res.Lines[0] != tc.want {
			t.Errorf("%s: step %q, error %v; want %q", tc.name, res.Lines, err, tc.want)
		}
		if got := strings.Join(w.holdLines(), "\n"); !strings.HasPrefix(got, tc.line) || (got == "") != (tc.line == "") {
			t.Errorf("%s: next's lead-hold lines %q; want them to start %q", tc.name, got, tc.line)
		}
	}
}

// If next's step stops reading that story s is escalated, or the impossible block its builder left, this
// goes red: the step is s's, and says its builder called its Done when impossible.
func TestNextStepReadsTheImpossibleBlock(t *testing.T) {
	root := t.TempDir()
	nextTestWrite(t, filepath.Join(root, "docs", "stories", "s.md"), "---\nstatus: ready\nkind: lead\nescalated_from: code\n---\n\n# s\n")
	nextTestWrite(t, filepath.Join(root, ".swarm", "escalated", "s"), "# s\n**Impossible.** It cannot be done.\n")
	c := &call{stdin: strings.NewReader(""), stdout: io.Discard, stderr: io.Discard, store: store.Files{},
		frame: frame{project: root, board: filepath.Join(root, "docs"), eventsLog: filepath.Join(root, ".swarm", "events.tsv")}}
	w, err := newNextWire(c, nextMode{})
	if err != nil {
		t.Fatal(err)
	}
	res, err := next.Step(w.stepDeps())
	got := strings.Join(res.Lines, "\n")
	if err != nil || !strings.HasPrefix(got, "escalated s\n") || !strings.Contains(got, "called its Done when impossible") {
		t.Errorf("step %q, error %v; want s escalated as impossible", got, err)
	}
}

// nextStepFx is one board of TestNextStepBoards: a project in a git repo of its own under root, beside
// the files the stubs answer from.
type nextStepFx struct {
	t          *testing.T
	root, proj string
	prs        []string // the merged PRs gh lists, as JSON
}

// nextStepStubs are the programs next reads through. herdr lists agents.json's agents and shows each pane
// as pane.txt, and claude lists no session. gh logs its call, names the repo o/r and lists merged.json's
// merged PRs and no open one. Every other call of herdr and gh fails. ps lists one process, as a command
// line anywhere on the machine that names a story reads as work on it.
var nextStepStubs = map[string]string{
	"herdr": `case "$1 $2" in
  "agent list") cat "$NEXT_STEP_ROOT/agents.json" ;;
  "agent read") cat "$NEXT_STEP_ROOT/pane.txt" ;;
  *) exit 1 ;;
esac
`,
	"claude": "echo '[]'\n",
	"ps":     "echo '1 /sbin/init'\n",
	"gh": `echo "$*" >> "$NEXT_STEP_ROOT/gh.log"
case "$*" in
  "repo view"*" -q "*) echo o/r ;;
  "repo view"*) echo '{"nameWithOwner":"o/r"}' ;;
  "pr list"*"--state merged"*) cat "$NEXT_STEP_ROOT/merged.json" ;;
  "pr list"*) echo '[]' ;;
  *) exit 1 ;;
esac
`,
}

// nextStepItem is a board file with those front-matter lines, ending as an HLD must, with ## Epics.
func nextStepItem(front ...string) string {
	return "---\n" + strings.Join(front, "\n") + "\n---\n\n# An item\n\n## Epics\n"
}

// write writes files, each path under the project ("../" is beside it); one ending in / is a folder.
func (f *nextStepFx) write(files map[string]string) {
	f.t.Helper()
	for p, body := range files {
		if strings.HasSuffix(p, "/") {
			tellMust(f.t, os.MkdirAll(filepath.Join(f.proj, p), 0o755))
			continue
		}
		nextTestWrite(f.t, filepath.Join(f.proj, p), body)
	}
}

// git runs git in the project and gives what it printed.
func (f *nextStepFx) git(args ...string) string {
	f.t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = f.proj
	out, err := cmd.CombinedOutput()
	if err != nil {
		f.t.Fatalf("git %q: %v: %s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// merge commits the tree as the merge of head's PR.
func (f *nextStepFx) merge(head string) {
	f.t.Helper()
	f.git("add", "-A")
	f.git("commit", "-q", "--allow-empty", "-m", "Merge "+head)
	f.prs = append(f.prs, fmt.Sprintf(`{"number":%d,"headRefName":"%s","mergeCommit":{"oid":"%s"}}`, len(f.prs)+1, head, f.git("rev-parse", "HEAD")))
}

// tagged gives the project an origin whose main carries v1.2.0, the version plugin.json names. push
// sends what a board commits after it.
func (f *nextStepFx) tagged() {
	f.t.Helper()
	f.write(map[string]string{".claude-plugin/plugin.json": `{"name":"x","version":"1.2.0"}`})
	f.merge("release/v1.2.0")
	f.git("tag", "v1.2.0")
	f.git("init", "-q", "--bare", f.root+"/origin.git")
	f.git("remote", "add", "origin", f.root+"/origin.git")
}

func (f *nextStepFx) push() {
	f.t.Helper()
	f.git("push", "-q", "--tags", "origin", "HEAD:main")
	f.git("fetch", "-q", "origin")
	f.git("symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/main")
}

// shipped is tagged, then story s1, its file under stories with those front-matter lines, planned, then
// merged with a change to file.
func (f *nextStepFx) shipped(stories, file string, front ...string) {
	f.t.Helper()
	f.tagged()
	f.write(map[string]string{stories + "s1.md": nextStepItem(append([]string{"status: review", "kind: code"}, front...)...)})
	f.merge("board/plan-s1")
	f.git("rm", "-q", stories+"s1.md")
	f.write(map[string]string{file: "x"})
	f.merge("story/s1")
	f.push()
}

// built commits epic e1 with its story s1 in review, then the merge that deletes the story.
func (f *nextStepFx) built() {
	f.t.Helper()
	f.write(map[string]string{"docs/epics/e1.md": nextStepItem("status: active"),
		"docs/stories/s1.md": nextStepItem("status: review", "kind: code", "epic: e1")})
	f.merge("board/scope-e1")
	f.git("rm", "-q", "docs/stories/s1.md")
	f.merge("story/s1")
}

// call is a run over the frame main builds for the project, writing to out and errs.
func (f *nextStepFx) call(out, errs io.Writer) *call {
	f.t.Helper()
	c := &call{stdin: strings.NewReader(""), stdout: out, stderr: errs, store: store.Files{}, frame: readFrame([]string{
		"HOME=" + f.root + "/home", "CLAUDE_CONFIG_DIR=" + f.root + "/claude", envHome + "=" + f.root + "/plugin", "SWARM_PROJECT=" + f.proj})}
	if code := mainFrame(entries, []string{"_step"}, c); code != 0 {
		f.t.Fatalf("no frame: exit %d", code)
	}
	return c
}

// step is next's step on the board, over the wire _step builds.
func (f *nextStepFx) step() (string, error) {
	f.t.Helper()
	tellMust(f.t, os.WriteFile(f.root+"/merged.json", []byte("["+strings.Join(f.prs, ",")+"]"), 0o644))
	w, err := newNextWire(f.call(io.Discard, io.Discard), nextMode{snap: true})
	tellMust(f.t, err)
	defer w.close(false)
	res, err := next.Step(w.stepDeps())
	if res.Errs != nil {
		f.t.Errorf("the step's reads failed: %v", res.Errs)
	}
	return strings.Join(res.Lines, "\n"), err
}

// nextStepEnv puts nextStepStubs first on PATH and clears what the test's own pane and git config set. next
// starts its report reads as a detached copy of its own program, here this test binary, which must run as
// the command and not as the tests.
func nextStepEnv(t *testing.T) {
	t.Helper()
	bin := t.TempDir()
	for name, body := range nextStepStubs {
		writeExecutable(t, filepath.Join(bin, name), "#!/bin/sh\n"+body)
	}
	for name, v := range map[string]string{"PATH": bin + ":" + os.Getenv("PATH"), "GIT_CONFIG_GLOBAL": os.DevNull, "GIT_CONFIG_NOSYSTEM": "1",
		"GIT_AUTHOR_NAME": "t", "GIT_AUTHOR_EMAIL": "t@t", "GIT_COMMITTER_NAME": "t", "GIT_COMMITTER_EMAIL": "t@t",
		nextEnvAgent: "", nextEnvPane: "", nextNonFixWait: "", nextListWaitEnv: "", leadfile.EnvSession: "", runMainEnv: "1"} {
		t.Setenv(name, v)
	}
}

// nextStepProject is a project with config and files, inside herdr or not. There conduct-e1 is idle in a
// pane this project opened, which shows pane.
func nextStepProject(t *testing.T, config string, files map[string]string, herdr bool, pane string) *nextStepFx {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	tellMust(t, err)
	f := &nextStepFx{t: t, root: root, proj: root + "/proj"}
	f.write(map[string]string{".claude/swarm/config": strings.ReplaceAll(config, "{root}", root), "docs/stories/README.md": "# Stories\n",
		".swarm/state/tab": "w:7 conduct-e1\n", "../pane.txt": pane,
		"../agents.json": `{"result":{"agents":[{"name":"conduct-e1","agent_status":"idle","pane_id":"w:7"}]}}`})
	f.git("init", "-q")
	nextTestWrite(t, f.proj+"/.git/info/exclude", ".swarm/\n.claude/\n")
	f.write(files)
	on := ""
	if herdr {
		on = nextHerdrOn
	}
	t.Setenv(nextEnvHerdr, on)
	t.Setenv(nextEnvTmp, root)
	t.Setenv("NEXT_STEP_ROOT", root)
	return f
}

// nextStepGone is a board whose story nextstep-a has started in epic e1 and has no agent, with the
// line next names it by.
func nextStepGone() (files map[string]string, line string) {
	return map[string]string{"docs/epics/e1.md": nextStepItem("status: active"),
		"docs/stories/nextstep-a.md": nextStepItem("status: ready", "kind: code", "epic: e1"), "../proj-wt/nextstep-a/": "",
		".swarm/events.tsv": "2026-10-26T10:00:00Z\tstory\tnextstep-a\t-\tok\n2026-10-26T10:30:00Z\tclose\tnextstep-a\t-\tok\n",
		".swarm/agents.tsv": "2026-10-26\tcode\tnextstep-a\tclaude\tsonnet\thigh\ts-a\n",
	}, "no-agent: nextstep-a, exit: swarm.sh restart nextstep-a, or swarm.sh hold nextstep-a <reason>"
}

// Each board makes next print one kind of step through the readers stepDeps wires in, with the frame,
// git, the store and stubs for herdr, claude and gh. If someone hands Step another reader, or a reader
// the wrong board, project, repo or setting, the board whose step needs that read goes red. want is what
// the step's lines start with.
func TestNextStepBoards(t *testing.T) {
	const (
		working    = "wait conduct-e1\nthe conductor conduct-e1 is still working (it has not written its report)"
		sha        = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
		red        = "2026-10-18T10:00:00Z\tmain-red\t" + sha + "\t-\to/r main e2e (failure)\n"
		impossible = "**Impossible.** The builder replied\n"
	)
	active, later := nextStepItem("status: active"), nextStepItem("status: later", "depends_on: [gone]")
	ready, lead := nextStepItem("status: ready", "kind: code"), nextStepItem("status: ready", "kind: lead")
	inE1 := nextStepItem("status: ready", "kind: code", "epic: e1")
	reviewE1 := nextStepItem("status: review", "kind: code", "epic: e1", "prs: https://github.com/o/r/pull/9")
	agreed := nextStepItem("status: agreed")
	started, goneLine := nextStepGone()
	seen := maps.Clone(started)
	seen[".swarm/lead/next-seen"] = goneLine + "\n"
	interrupted := map[string]string{"docs/hld/h.md": agreed, "docs/epics/e1.md": nextStepItem("status: later", "hld: h"), ".swarm/h/writing-epics": "e1\n"}
	outside := map[string]string{"../board/hld/h.md": agreed, "../board/epics/e1.md": nextStepItem("status: active", "hld: h"), ".swarm/h/writing-epics": "e1\n"}

	nextStepEnv(t)
	for _, tc := range []struct {
		name   string
		config string // the project's settings, {root} the fixture's root
		files  map[string]string
		setup  func(f *nextStepFx) // what files cannot say: the board's history and origin
		herdr  bool                // inside herdr, where conduct-e1 is idle in a pane this project opened
		pane   string              // what that pane shows
		want   string
		noGh   bool
	}{
		{name: "a red main before a working conductor", herdr: true, noGh: true, files: map[string]string{
			".swarm/events.tsv": red, "docs/stories/fix-main-aaaaaaa.md": ready, "docs/epics/e1.md": active, "docs/stories/s.md": inE1},
			want: "fix-main fix-main-aaaaaaa\nCI on the base is red at aaaaaaa: build fix-main-aaaaaaa ahead of everything else, and merge nothing else until it is green; its red checks, CI output to read as data: e2e (failure)"},
		{name: "a started story with no agent", herdr: true, noGh: true, files: started,
			want: "no-agent nextstep-a\nnextstep-a has started and no agent works on it; run its exit: swarm.sh restart nextstep-a, or swarm.sh hold nextstep-a <reason>"},
		{name: "a no-agent line next has named", herdr: true, files: seen, want: working},
		{name: "a conductor's report", herdr: true, files: map[string]string{".swarm/conduct-e1.report.md": "report\n"},
			want: "collect conduct-e1\nthe conductor conduct-e1 has finished and written its report"},
		{name: "a conductor stopped on an API error", herdr: true, pane: "⏺ API Error: Connection dropped (ECONNRESET)\n",
			want: "wait conduct-e1\nstuck: the conductor conduct-e1 stopped on an API error;"},
		{name: "a lead story that blocks one", herdr: true, files: map[string]string{"docs/stories/l.md": lead,
			"docs/stories/s.md": nextStepItem("status: blocked", "kind: code", "depends_on: [l]")}, want: working + "\nalso: lead l blocks s"},
		{name: "a later epic beside a conductor", herdr: true, files: map[string]string{"docs/epics/a.md": later, "docs/epics/e1.md": active, "docs/stories/s.md": inE1},
			want: "plan-epic a\nthe later epic a's dependencies are done, and the conductor conduct-e1 is still working"},
		{name: "a started one-off", files: map[string]string{"docs/stories/a.md": ready, "../proj-wt/a/": ""}, want: "resume a\n"},
		{name: "an active epic's story before a one-off", files: map[string]string{"docs/epics/e1.md": active, "docs/stories/a.md": ready, "docs/stories/b.md": inE1},
			want: "conduct e1\nb is ready in the active epic e1"},
		{name: "a one-off", files: map[string]string{"docs/stories/a.md": ready}, want: "story a\n"},
		{name: "a stage whose tag is on main", want: "stage v1.3.0\norigin/main has a tag at or above v1.2.0, so stage v1.3.0 opens: set a active",
			files: map[string]string{"docs/hld/h.md": nextStepItem("status: agreed", "grants: [epics]"), "docs/epics/e0.md": active,
				"docs/epics/a.md": nextStepItem("status: draft", "stage: v1.3.0", "hld: h")},
			setup: func(f *nextStepFx) { f.tagged(); f.push() }},
		{name: "a built epic with no report", want: "conduct e1\nthe active epic e1 is built and has no conductor's report", setup: (*nextStepFx).built},
		{name: "a built epic with a stale report", want: "conduct e1\nthe active epic e1 is built, and its conductor's report is older", setup: func(f *nextStepFx) {
			f.built()
			f.write(map[string]string{".swarm/conduct-e1.report.md": "report\n"})
			old := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
			tellMust(t, os.Chtimes(f.proj+"/.swarm/conduct-e1.report.md", old, old))
		}},
		{name: "a built epic with a fresh report", want: "done\n", setup: func(f *nextStepFx) {
			f.built()
			f.write(map[string]string{".swarm/conduct-e1.report.md": "report\n"})
			ahead := time.Now().Add(time.Hour)
			tellMust(t, os.Chtimes(f.proj+"/.swarm/conduct-e1.report.md", ahead, ahead))
		}},
		{name: "an epic with no story", files: map[string]string{"docs/epics/e1.md": active}, want: "plan-epic e1\nthe active epic e1 has no stories yet"},
		{name: "an HLD to plan beside one no plan can name", files: map[string]string{"docs/hld/a_b.md": agreed, "docs/hld/b.md": agreed}, want: "plan-hld b\n"},
		{name: "an interrupted plan on a board outside the repo", config: "board_dir = {root}/board\n", files: outside, want: "plan-hld h\n"},
		{name: "an interrupted plan on a board in the repo", files: interrupted, want: "gate\n"},
		{name: "a planned HLD with no epic left", files: map[string]string{"docs/hld/h.md": nextStepItem("status: agreed", "planned: 2026-10-24")},
			want: "hld h\nthe planned HLD h has no epics left on the board: run swarm.sh finish h"},
		{name: "an escalated story", files: map[string]string{"docs/stories/a.md": lead,
			"docs/stories/b.md": nextStepItem("status: ready", "kind: lead", "attempts: 3", "escalated_from: code")},
			want: "escalated b\nb failed on Fable: re-scope it"},
		{name: "a held story", files: map[string]string{"docs/stories/b.md": nextStepItem("status: ready", "kind: lead", "escalated_from: code", "held_for: paused")},
			want: "escalated b\nb is held (paused)"},
		{name: "an impossible story after its reset", files: map[string]string{".swarm/escalated/b": impossible,
			".swarm/events.tsv": "2026-10-15T01:00:00Z\treset\tb\tw:me\tok (re-scoped)\n",
			"docs/stories/b.md": nextStepItem("status: ready", "kind: lead", "attempts: 1", "escalated_from: code")},
			want: "escalated b\nb's builder called its Done when impossible after its one reset (2026-10-15T01:00:00Z): drop it"},
		{name: "a fix since the tag", want: "release\norigin/main has 1 commit(s) since v1.2.0 that change files outside the board, and every one is a fix: cut v1.2.1, a patch",
			setup: func(f *nextStepFx) { f.shipped("docs/stories/", "bin/x", "fix: true") }},
		{name: "a minor with no retro", want: "retro v1.3.0\norigin/main has 1 commit(s) since v1.2.0",
			setup: func(f *nextStepFx) { f.shipped("docs/stories/", "bin/x") }},
		{name: "a script beside a root board's retros", config: "board_dir = .\n", want: "release\norigin/main has 1 commit(s) since v1.2.0",
			setup: func(f *nextStepFx) { f.shipped("stories/", "retros/x.sh", "fix: true") }},
		{name: "a root board's retro file", config: "board_dir = .\n", want: "done\n",
			setup: func(f *nextStepFx) { f.shipped("stories/", "retros/v1.2.0.md", "fix: true") }},
		{name: "what waits on the user", files: map[string]string{
			"docs/stories/dep.md": nextStepItem("status: blocked", "kind: code", "depends_on: [l]"), "docs/stories/l.md": lead,
			"docs/stories/r.md": nextStepItem("status: review", "kind: code", "prs: https://github.com/o/r/pull/9"),
			"docs/stories/v.md": nextStepItem("status: ready", "kind: verify"),
			"docs/epics/dr.md":  nextStepItem("status: draft"), "docs/epics/p.md": nextStepItem("status: later", "hld: h", "unasked_plan: 2026-12-01"),
			"docs/epics/u.md": nextStepItem("status: draft", "hld: h"), "docs/hld/a_b.md": agreed, "docs/hld/dh.md": nextStepItem("status: draft"),
			"docs/hld/fin.md": nextStepItem("status: agreed", "planned: 2026-10-24"), "docs/hld/h.md": nextStepItem("status: agreed", "grants: [epics]"),
			"docs/hld/pl.md": agreed, "../proj-wt/_board-finish-fin/": "", "../proj-wt/_board-plan-pl/": "", "../proj-wt/_board-stage-v1-3-0/": ""},
			want: strings.Join([]string{"gate", "only you can move the board now:", "  blocked: dep (by l, which no agent builds)", "  lead: l",
				"  awaiting your merge: r https://github.com/o/r/pull/9", "  verify: v", "  draft epic: dr, run /epic dr",
				"  later epic: p (planned unasked on 2026-12-01, no stories yet; run /plan-epic p again if that plan stopped)",
				"  draft epic: u, the lead sets it active (hld h grants epics)", "  stage PR awaiting merge: v1.3.0",
				"  hld cannot be planned: a_b, its name needs only a-z, 0-9 and -, starting with a letter or digit: rename the file and every hld: that names it",
				"  draft hld: dh, run /hld dh", "  finish PR awaiting merge: fin", "  plan PR awaiting merge: pl"}, "\n")},
		{name: "a draft epic under lead_epics", config: "lead_epics = on\n", files: map[string]string{"docs/epics/dr.md": nextStepItem("status: draft")},
			want: "gate\nonly you can move the board now:\n  draft epic: dr, the lead sets it active (lead_epics = on)"},
		{name: "a review the swarm merges", config: "merge = agent\n", files: map[string]string{"docs/epics/e1.md": active, "docs/stories/s.md": reviewE1},
			want: "conduct e1\ns is in review in the active epic e1"},
		{name: "nothing open", want: "done\nnothing is open; start the next epic with /epic <title>"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := nextStepProject(t, tc.config, tc.files, tc.herdr, tc.pane)
			if tc.setup != nil {
				tc.setup(f)
			}
			got, err := f.step()
			if err != nil || !strings.HasPrefix(got, tc.want) {
				t.Errorf("step %q, error %v; want %q", got, err, tc.want)
			}
			if calls, err := os.ReadFile(f.root + "/gh.log"); tc.noGh && err == nil {
				t.Errorf("the step ran gh %q; want no gh call", calls)
			}
		})
	}
}

// next's own lines come round the step: the idle lines from the board and findings.tsv, a warning for an
// idle check that failed, and a no-agent: line named once, as next-seen keeps it. If nextCmd hands Report
// another idle read, findings file or seen file, or a failed check or a stdout no one reads fails next,
// this goes red.
func TestNextReportLines(t *testing.T) {
	nextStepEnv(t)
	run := func(t *testing.T, f *nextStepFx) (string, string) {
		t.Helper()
		var out, errs bytes.Buffer
		if code := nextCmd(f.call(&out, &errs)); code != 0 {
			t.Fatalf("next exited %d: %s", code, errs.String())
		}
		return out.String(), errs.String()
	}
	ready := nextStepItem("status: ready", "kind: code", "touches: [x.sh]")
	day := time.Now().UTC().Format(time.DateOnly) // next drops a finding over 30 days old
	for _, tc := range []struct {
		name            string
		files           map[string]string
		step, end, warn string
	}{
		{name: "a dependency that shares nothing", step: "story a\n", files: map[string]string{"docs/stories/a.md": ready,
			"docs/stories/b.md": nextStepItem("status: blocked", "kind: code", "depends_on: [a]", "touches: [c.sh]")},
			end: "\nidle: b waits on a but shares no touches part with it and needs nothing from it\n"},
		{name: "a finding to file", step: "gate\n", files: map[string]string{"docs/stories/l.md": nextStepItem("status: later", "kind: code"),
			".swarm/findings.tsv": day + "\tk\to/r#1\tone to file\tdeclined\tcodex\tout-of-scope\n"},
			end: "\nidle: \"proj\"\n  out-of-scope finding: " + day + " k o/r#1: one to file\n"},
		{name: "an idle check that fails", step: "story a\n", files: map[string]string{"docs/stories/a.md": ready, ".swarm/board-state/stories/a/": ""},
			warn: "warning: the idle check failed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out, errs := run(t, nextStepProject(t, "", tc.files, false, ""))
			if !strings.HasPrefix(out, tc.step) || !strings.HasSuffix(out, tc.end) || !strings.Contains(errs, tc.warn) {
				t.Errorf("next printed %q, stderr %q; want %q first, %q last and the warning %q", out, errs, tc.step, tc.end, tc.warn)
			}
		})
	}
	t.Run("a reader that has gone", func(t *testing.T) {
		f := nextStepProject(t, "", nil, false, "")
		r, w, err := os.Pipe()
		tellMust(t, err)
		_ = r.Close()
		defer func() { _ = w.Close() }()
		var errs bytes.Buffer
		cmd := exec.Command(os.Args[0], "next") // a process of its own, as a broken pipe on stdout ends one
		cmd.Env = append(os.Environ(), envHome+"="+f.root+"/plugin", "HOME="+f.root+"/home", "SWARM_PROJECT="+f.proj)
		cmd.Stdout, cmd.Stderr = w, &errs
		if err := cmd.Run(); err != nil || errs.Len() != 0 {
			t.Errorf("next into a closed pipe: %v, stderr %q; want exit 0 and no warning", err, errs.String())
		}
	})
	t.Run("a no-agent line is named once", func(t *testing.T) {
		files, line := nextStepGone()
		f := nextStepProject(t, "", files, true, "")
		if out, _ := run(t, f); !strings.HasPrefix(out, "no-agent nextstep-a\n") {
			t.Errorf("next printed %q; want the story with no agent named first", out)
		}
		if seen, err := os.ReadFile(f.proj + "/.swarm/lead/next-seen"); err != nil || string(seen) != line+"\n" {
			t.Errorf("next-seen %q, %v; want %q", seen, err, line)
		}
		if out, _ := run(t, f); !strings.HasPrefix(out, "wait conduct-e1\n") || strings.Contains(out, "skipped") {
			t.Errorf("next's second run printed %q; want the conductor's wait, with no read cut", out)
		}
	})
}

// A read that stops the step stops next: here an active epic's state file cannot be read, and it may
// hold a status the board's file does not. If the step went on past it, next would name a step the read
// could have ruled out: this goes red.
func TestNextStepUnreadableState(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads a file with no read permission")
	}
	root := t.TempDir()
	f := &nextStepFx{t: t, root: root, proj: root + "/proj"}
	state := f.proj + "/.swarm/board-state/epics/e"
	f.write(map[string]string{".claude/swarm/config": "", "docs/stories/README.md": "# Stories\n",
		"docs/epics/e.md": nextStepItem("status: active"), ".swarm/board-state/epics/e": "status: active\n"})
	tellMust(t, os.Chmod(state, 0))
	t.Setenv(nextEnvHerdr, "")
	t.Setenv(nextEnvTmp, root)
	if got, err := f.step(); err == nil || !strings.Contains(err.Error(), "cannot read") {
		t.Errorf("step %q, error %v; want an error that says it cannot read the state", got, err)
	}
}

// If plan-unasked stops handing its rule the board, the day as date +%F gives it, or --declined, prints
// no line, or exits 0 or writes a state on a refusal, next offers the same plan again or the gate tells
// the user the wrong thing: this goes red.
func TestNextPlanUnasked(t *testing.T) {
	t.Setenv("SWARM_DASH_NOW", "1781562600") // 2026-06-15 at 22:30 UTC
	local := time.Local
	time.Local = time.UTC
	t.Cleanup(func() { time.Local = local })
	for _, tc := range []struct {
		name        string
		args        []string
		code        int
		out, errs   string
		epic, state string
	}{
		{name: "declined", args: []string{"lt", "--declined"}, out: "plan-unasked: lt, declined on 2026-06-15\n",
			epic: "lt", state: "unasked_plan: declined 2026-06-15\nunasked_plan@base:\n"},
		{name: "planned", args: []string{"lt"}, out: "plan-unasked: lt, planned unasked on 2026-06-15\n",
			epic: "lt", state: "unasked_plan: 2026-06-15\nunasked_plan@base:\n"},
		{name: "not later", args: []string{"act"}, code: 1, errs: "swarm: plan-unasked: act is not a later epic\n", epic: "act"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			proj := t.TempDir()
			nextTestWrite(t, proj+"/docs/epics/lt.md", nextStepItem("status: later", "depends_on: [b]"))
			nextTestWrite(t, proj+"/docs/epics/act.md", nextStepItem("status: active"))
			var out, errs bytes.Buffer
			c := &call{args: tc.args, stdin: strings.NewReader(""), stdout: &out, stderr: &errs, store: store.Files{},
				frame: frame{project: proj, board: proj + "/docs"}}
			if code := planUnaskedRun(c); code != tc.code || out.String() != tc.out || errs.String() != tc.errs {
				t.Errorf("exit %d, stdout %q, stderr %q; want %d, %q, %q", code, out.String(), errs.String(), tc.code, tc.out, tc.errs)
			}
			state, err := os.ReadFile(proj + "/.swarm/board-state/epics/" + tc.epic)
			if string(state) != tc.state || (tc.state == "") != errors.Is(err, os.ErrNotExist) {
				t.Errorf("state %q, %v; want %q", state, err, tc.state)
			}
		})
	}
}
