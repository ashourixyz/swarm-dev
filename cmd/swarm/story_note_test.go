package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const storyNoteTestURL = "https://github.com/o/r/pull/7"

// storyNoteTestHerdr lists conduct-e, working in pane w:7, and answers nothing else.
const storyNoteTestHerdr = `#!/bin/sh
[ "$1 $2" = "agent list" ] || exit 1
echo '{"result":{"agents":[{"name":"conduct-e","pane_id":"w:7","agent_status":"working"}]}}'
`

// storyNoteTestClaude is claude, whose list has no session: conduct-e has none on record, so its state
// is herdr's working, busy, and no prompt goes.
const storyNoteTestClaude = `#!/bin/sh
[ "$1 $2" = "agents --json" ] || exit 1
echo '[]'
`

// storyNoteTestSwarm is a bin/swarm.sh whose arms know conduct-e, for epic e.
const storyNoteTestSwarm = `#!/bin/sh
case "$1" in
  _conduct-epic) echo "${2#conduct-}" ;;
  *) echo "stub swarm.sh: no answer for $*" >&2; exit 9 ;;
esac
`

// storyNoteTestProject is a project on disk, its board items given as path under docs/ to front matter.
type storyNoteTestProject struct {
	dir string
	env []string
}

func storyNoteTestNew(t *testing.T, items map[string]string) storyNoteTestProject {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "proj")
	bin := t.TempDir()
	write := func(path, text string, mode os.FileMode) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), mode); err != nil {
			t.Fatal(err)
		}
	}
	for name, fm := range items {
		write(filepath.Join(dir, "docs", name+".md"), "---\n"+fm+"\n---\n", 0o644)
	}
	write(filepath.Join(dir, ".git", "HEAD"), "ref: refs/heads/main\n", 0o644) // repo_dir takes only a repo
	write(filepath.Join(dir, ".swarm", "state", "e"), "w:7 conduct-e\n", 0o644)
	write(filepath.Join(dir, ".swarm", "events.tsv"),
		"2026-12-20T00:00:00Z\tstory\tfix-main-abc1234\tw:7\tok\n", 0o644)
	writeExecutable(t, filepath.Join(bin, "herdr"), storyNoteTestHerdr)
	writeExecutable(t, filepath.Join(bin, "claude"), storyNoteTestClaude)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	home := bridgeStub(t, storyNoteTestSwarm)
	env := handoff()
	for i, kv := range env {
		if rest, ok := strings.CutPrefix(kv, "SWARMDEV_HOME="); ok && rest != "" {
			env[i] = "SWARMDEV_HOME=" + home
			continue
		}
		env[i] = strings.Replace(kv, "=/proj", "="+dir, 1)
	}
	return storyNoteTestProject{dir: dir, env: env}
}

// inbox is what conduct-e's inbox holds, "" when it was sent nothing.
func (p storyNoteTestProject) inbox() string {
	b, _ := os.ReadFile(filepath.Join(p.dir, ".swarm", "inbox", "conduct-e.md"))
	return string(b)
}

// Epic f has no conductor, so the ready now: line shows what each of the entry's board reads gave. It
// goes red when AgentKind takes the lead's l, OneOffStarted misses started w's worktree, RepoDir loses
// held h's, or Graph loses s2.
func TestStoryNoteReadsTheBoard(t *testing.T) {
	p := storyNoteTestNew(t, map[string]string{
		"epics/f":    "status: active",
		"stories/h":  "status: blocked\ndepends_on: [s]\nepic: f\nheld_by: s",
		"stories/l":  "status: blocked\ndepends_on: [s]\nepic: f\nkind: lead",
		"stories/s2": "status: blocked\ndepends_on: [s]\nepic: f",
		"stories/w":  "status: blocked\ndepends_on: [s]\nepic: f\nkind: code",
	})
	for _, slug := range []string{"h", "w"} {
		if err := os.MkdirAll(p.dir+"-wt/"+slug, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	r := runFixture(t, p.env, "", "_story-note", storyNoteTestURL, "s", "f", "")
	want := "ready now: s2 h (held) (of epic f); no conductor runs for it yet\n"
	if r.code != 0 || r.stdout != want || r.stderr != "" {
		t.Errorf("code %d, stdout %q, stderr %q; want 0, %q, nothing", r.code, r.stdout, r.stderr, want)
	}
	if got := p.inbox(); got != "" {
		t.Errorf("conduct-e, of epic e, was sent %q; want nothing", got)
	}
}

// It goes red when <why> does not reach the note, when the note asks for the finish: line with a why or
// lacks it without one, or when a fix-main story's owner (NoteGroup) is not told.
func TestStoryNoteToTheConductor(t *testing.T) {
	for _, tc := range []struct {
		name, slug, epic, why string
		want, not             string
	}{
		{"why", "s", "e", "CI on main is red", "The PR " + storyNoteTestURL + " of story s just merged, but CI on main is red.\n", "finish:"},
		{"none left", "s", "e", "", "it made no story of epic e ready to start.\nfinish: epic e has no agent work left\n", "but"},
		{"fix-main", "fix-main-abc1234", "-", "", "of story fix-main-abc1234, the fix-main story you started, just merged.\n", "with no epic"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := storyNoteTestNew(t, map[string]string{"epics/e": "status: active", "stories/s": "status: done\nepic: e"})
			r := runFixture(t, p.env, "", "_story-note", storyNoteTestURL, tc.slug, tc.epic, tc.why)
			if r.code != 0 || r.stdout != "noted conduct-e\n" || r.stderr != "" {
				t.Errorf("code %d, stdout %q, stderr %q; want 0, the noted line, nothing", r.code, r.stdout, r.stderr)
			}
			if got := p.inbox(); !strings.Contains(got, tc.want) || strings.Contains(got, tc.not) {
				t.Errorf("the inbox holds %q; want %q in it and no %q", got, tc.want, tc.not)
			}
		})
	}
}

// A call that lost <why> must not run: its note would tell the conductor to start what merge held back.
func TestStoryNoteRefusesOtherArguments(t *testing.T) {
	for _, args := range [][]string{
		nil,
		{storyNoteTestURL, "s", "e"},
		{storyNoteTestURL, "s", "e", "", "x"},
		{"", "s", "e", ""},
		{storyNoteTestURL, "", "e", ""},
		{storyNoteTestURL, "s", "", ""},
	} {
		p := storyNoteTestNew(t, map[string]string{"epics/e": "status: active"})
		r := runFixture(t, p.env, "", append([]string{"_story-note"}, args...)...)
		if r.code != exitUsage || r.stdout != "" || !strings.HasPrefix(r.stderr, "swarm: _story-note takes <url> <slug> <epic> <why>") {
			t.Errorf("%q: code %d, stdout %q, stderr %q; want %d, nothing, the usage line", args, r.code, r.stdout, r.stderr, exitUsage)
		}
		if got := p.inbox(); got != "" {
			t.Errorf("%q: conduct-e was sent %q; want nothing", args, got)
		}
	}
}

// A board it cannot read ends it with 1, for merge's warning, and it goes red when that exits 0.
func TestStoryNoteFailsOnAnUnreadableStory(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root reads every file")
	}
	p := storyNoteTestNew(t, map[string]string{"epics/e": "status: active", "stories/s2": "status: blocked\nepic: e"})
	if err := os.Chmod(filepath.Join(p.dir, "docs", "stories", "s2.md"), 0); err != nil {
		t.Fatal(err)
	}
	r := runFixture(t, p.env, "", "_story-note", storyNoteTestURL, "s", "e", "")
	if r.code != 1 || !strings.Contains(r.stderr, "swarm: _story-note: cannot read ") || p.inbox() != "" {
		t.Errorf("code %d, stderr %q, inbox %q; want 1, the read's error, nothing sent", r.code, r.stderr, p.inbox())
	}
}

// The _conductor-note entry sends the file it is given to the group's conductor, with the finish: line when
// NOTE_FINISH is set and the group has no work left, and prints the ready now: line for a group with no
// conductor. If it dropped NOTE_FINISH or the slugs, or took its arguments in another order, this goes red.
func TestConductorNoteEntry(t *testing.T) {
	p := storyNoteTestNew(t, map[string]string{"epics/e": "status: active", "epics/f": "status: active",
		"stories/s": "status: done\nepic: e", "stories/s2": "status: ready\nepic: f"})
	note := filepath.Join(t.TempDir(), "note.md")
	if err := os.WriteFile(note, []byte("The PR merged.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	want := "ready now: s2 (of epic f); no conductor runs for it yet\n"
	if r := runFixture(t, p.env, "", "_conductor-note", "f", note, "s2"); r.code != 0 || r.stdout != want || r.stderr != "" {
		t.Errorf("epic f: code %d, stdout %q, stderr %q; want 0, %q, nothing", r.code, r.stdout, r.stderr, want)
	}
	t.Setenv(conductorNoteFinishEnv, "1")
	if r := runFixture(t, p.env, "", "_conductor-note", "e", note); r.code != 0 || r.stdout != "noted conduct-e\n" || r.stderr != "" {
		t.Errorf("epic e: code %d, stdout %q, stderr %q; want 0, the noted line, nothing", r.code, r.stdout, r.stderr)
	}
	if got, want := p.inbox(), "The PR merged.\nfinish: epic e has no agent work left"; !strings.Contains(got, want) {
		t.Errorf("the inbox holds %q; want %q in it", got, want)
	}
}
