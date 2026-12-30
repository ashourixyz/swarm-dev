package main

import (
	"bytes"
	"io"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/touchesrows"
)

// If the story entry stops refusing a run outside herdr first, or reads its arguments other than the
// story arm did (three of them, an unknown second one, no slug, or an empty slug before --strict, which
// goes on to Build's "no story"), each with exit 1, its line on stderr and kept,
// and nothing on stdout, this goes red.
func TestStoryRefusals(t *testing.T) {
	inHerdr := []string{"HERDR_ENV=1"}
	for _, c := range []struct {
		name    string
		environ []string
		args    []string
		want    string
	}{
		{"outside herdr", nil, []string{"s"}, "not running inside a herdr pane (HERDR_ENV != 1)"},
		{"outside herdr, before the arguments", []string{"HERDR_ENV=0"}, []string{"a", "b", "c"}, "not running inside a herdr pane (HERDR_ENV != 1)"},
		{"three arguments", inHerdr, []string{"a", "--strict", "c"}, "story: too many arguments: a --strict c"},
		{"an unknown second argument", inHerdr, []string{"s", "--fast"}, "story: unknown argument '--fast'"},
		{"no slug", inHerdr, nil, storyNoSlug},
		{"an empty slug", inHerdr, []string{""}, storyNoSlug},
		{"--strict and no slug", inHerdr, []string{"--strict"}, storyNoSlug},
		{"an empty slug before --strict", inHerdr, []string{"", "--strict"}, "no story /proj/docs/stories/.md"},
	} {
		t.Run(c.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			call := &call{args: c.args, stdout: &stdout, stderr: &stderr, store: store.Files{},
				frame: readFrame(append(handoff(), "SWARMDEV_STARTS_PER_REVIEW=3")), kept: &frameKept{}}
			code := storyRun(call, c.environ)
			if code != 1 || stdout.String() != "" || stderr.String() != "swarm: "+c.want+"\n" {
				t.Errorf("story %q: code %d, stdout %q, stderr %q; want 1, nothing and %q", c.args, code, stdout.String(), stderr.String(),
					"swarm: "+c.want+"\n")
			}
			if call.kept.die != c.want {
				t.Errorf("story %q kept %q; want %q", c.args, call.kept.die, c.want)
			}
		})
	}
}

// If the story entry hands its rules anything but the project's own board, settings, repo, gh and load,
// this goes red: story me, of epic b, clashes with story run of epic a, whose open PR stack_on_clash
// stacks it on, and origin then gets a build of me that another machine started, with an open PR.
func TestStoryDepsReadTheProject(t *testing.T) {
	p, board := unblockTestProject(t)
	g := unblockTestGit(t, p)
	origin := filepath.Join(filepath.Dir(p), "origin.git")
	g("init", "-q", "--bare", origin)
	g("remote", "add", "origin", origin)
	g("push", "-q", "origin", "HEAD:refs/heads/main", "HEAD:refs/heads/story/run")
	unblockTestItem(t, filepath.Join(board, "epics"), "a", "status: active")
	unblockTestItem(t, filepath.Join(board, "epics"), "b", "status: active")
	unblockTestItem(t, filepath.Join(board, "stories"), "run", "status: review", "kind: code", "epic: a", "touches: [lib/a.sh]")
	unblockTestItem(t, filepath.Join(board, "stories"), "me", "status: ready", "kind: code", "epic: b", "touches: [lib/a.sh]")
	bin := filepath.Dir(loadStubs(t, "9.00", "1"))
	writeExecutable(t, filepath.Join(bin, "gh"), "#!/bin/sh\necho https://github.com/o/r/pull/7\n")
	writeExecutable(t, filepath.Join(bin, "herdr"), "#!/bin/sh\necho '{\"result\":{\"agents\":[],\"panes\":[]}}'\n")

	environ := append(handoff(), "SWARMDEV_STARTS_PER_REVIEW=3")
	c := &call{args: []string{"me"}, stdout: io.Discard, stderr: io.Discard, store: store.Files{}, frame: readFrame(environ), kept: &frameKept{}}
	c.frame.project, c.frame.board, c.frame.eventsLog = p, board, filepath.Join(p, ".swarm/events.tsv")
	c.frame.settings = []setting{{key: "max_load", value: "2"}, {key: unblockStackOnClashKey, value: unblockOn}}
	d, err := storyDeps(c, "me", environ)
	if err != nil {
		t.Fatal(err)
	}
	if on, err := d.ClashParent(); on != "run" || err != nil {
		t.Errorf("ClashParent = %q, %v; want run", on, err)
	}
	if got := d.Overlap(touchesrows.OverlapStart{Slug: "me", Strict: true}); !strings.Contains(got.Refusal, "run") {
		t.Errorf("Overlap = %+v; want a refusal that names run", got)
	}
	g("push", "-q", "origin", "HEAD:refs/heads/story/me") // after ClashParent, as a story with a build does not stack
	if !d.StartedElsewhere(p) {
		t.Error("StartedElsewhere = false; want true, as origin has story/me and this machine has no build of it")
	}
	if why := d.OldBuild(p, "main"); !strings.Contains(why, "has an open PR") {
		t.Errorf("OldBuild = %q; want its open PR", why)
	}
	if err := d.LoadHold(); err == nil || !strings.Contains(c.kept.die, "max_load") {
		t.Errorf("LoadHold = %v, kept %q; want the start held at a load of 9 on one core", err, c.kept.die)
	}
	if got, err := d.Stack(p, unblockWorktreeFor(p, "me"), []string{"run"}); err != nil || !slices.Equal(got.Branches, []string{"story/run"}) {
		t.Errorf("Stack = %+v, %v; want it on story/run", got, err)
	}
}

// If the story entry dropped its board worktree check, or made it after its first read of the board, a
// SWARM_PROJECT left naming a board PR's worktree would start a story from that PR's stale copy: this goes
// red. The worktree's board holds no story, so a run that read it would say so.
func TestStoryRefusesABoardWorktree(t *testing.T) {
	b := baseSetup(t)
	proj, err := filepath.EvalSymlinks(b.svc)
	if err != nil {
		t.Fatal(err)
	}
	wt := proj + "-wt/_board-x"
	baseGit(t, proj, "worktree", "add", "-q", "-b", "board/x", wt)
	var stdout, stderr bytes.Buffer
	environ := []string{"HERDR_ENV=1"}
	c := &call{args: []string{storyStrict, "s"}, stdout: &stdout, stderr: &stderr, store: store.Files{}, kept: &frameKept{},
		frame: readFrame([]string{envHome + "=" + wt, envProject + "=" + wt, envBoard + "=" + wt + "/docs", "SWARMDEV_STARTS_PER_REVIEW=3"})}
	want := "story: " + wt + " is a board PR's worktree, whose board is a stale copy; run it from the main checkout " + proj + " (SWARM_PROJECT=" + proj + ")"
	if code := storyRun(c, environ); code != 1 || stdout.String() != "" || stderr.String() != "swarm: "+want+"\n" || c.kept.die != want {
		t.Errorf("story in a board worktree: code %d, stdout %q, stderr %q, kept %q; want 1, nothing and %q", code, stdout.String(), stderr.String(), c.kept.die, want)
	}
}
