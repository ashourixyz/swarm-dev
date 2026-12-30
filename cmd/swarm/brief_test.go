package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/brief"
)

// briefProject is a project at root/proj, no git repo, with story s1 under docs/ touching the given
// files, and the frame a run of _brief gets for it: the board outside git (so no git runs for the
// story's path), merge = human and the project brief's path.
func briefProject(t *testing.T, touches string) (proj string, env []string) {
	t.Helper()
	root := t.TempDir()
	proj = filepath.Join(root, "proj")
	if err := os.MkdirAll(proj+"/docs/stories", 0o755); err != nil {
		t.Fatal(err)
	}
	story := "---\nstatus: ready\nkind: code\ntouches: [" + touches + "]\n---\n\n# s1\n\n**Done when:**\n- it holds\n"
	if err := os.WriteFile(proj+"/docs/stories/s1.md", []byte(story), 0o644); err != nil {
		t.Fatal(err)
	}
	return proj, []string{"SWARMDEV_HOME=" + root + "/plugin", "SWARMDEV_PROJECT=" + proj, "SWARMDEV_BOARD=" + proj + "/docs",
		"SWARMDEV_BOARD_REL=docs/", "SWARMDEV_BOARD_IN_REPO=0", "SWARMDEV_CFG_merge=human",
		"SWARMDEV_PROJECT_BRIEF=" + proj + "/.claude/swarm/brief.md"}
}

// _brief <slug> <src> <base> prints the story's brief on stdout from the frame's settings, with
// ProjectRules' warning on stderr, exits 0 and writes nothing. A story git tracks on a board at the
// repo's root is named, and deleted, by its path from there. If the entry drops an argument, a setting,
// the board's path or the warning, this goes red.
func TestBriefEntry(t *testing.T) {
	proj, env := briefProject(t, "x.sh")
	got := runFixture(t, env, "", "_brief", "s1", proj, "dev")
	start := "Implement " + proj + "/docs/stories/s1.md (this worktree is proj). Its **Done when** is the acceptance.\n"
	for _, want := range []string{"Never merge, by any route (a human merges).", "merge origin/dev into your branch", "Open the PR against `dev`"} {
		if !strings.Contains(got.stdout, want) {
			t.Errorf("the brief lacks %q:\n%s", want, got.stdout)
		}
	}
	missing := "swarm: " + filepath.Dir(proj) + "/plugin/rules.md is missing, so this brief carries none of swarm-dev's rules\n"
	if got.code != 0 || !strings.HasPrefix(got.stdout, start) || got.stderr != missing || len(got.writes) != 0 {
		t.Errorf("_brief: code %d, stdout starts %q, stderr %q, writes %v; want 0, %q, %q, none",
			got.code, strings.SplitN(got.stdout, "\n", 2)[0], got.stderr, got.writes, start, missing)
	}

	root := proj + "/docs" // the repo and the board are one folder, as board_dir = . makes them
	for _, args := range [][]string{{"init", "-q"}, {"add", "stories/s1.md"}} {
		if out, err := exec.Command("git", append([]string{"-C", root}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %q: %v: %s", args, err, out)
		}
	}
	got = runFixture(t, append(env, "SWARMDEV_PROJECT="+root, "SWARMDEV_BOARD_REL=", "SWARMDEV_BOARD_IN_REPO=1"), "", "_brief", "s1", root, "main")
	if want := "Delete stories/s1.md in your PR, and nothing else under stories/."; !strings.Contains(got.stdout, want) {
		t.Errorf("the brief of a board at the root lacks %q:\n%s", want, got.stdout)
	}
}

// With the slug alone, the repo is the story's repo: and the base main, as bash's test hook had it; a
// project that is no git repo exits briefNoRepo with RepoDir's line. If the entry reads another repo
// or base, or swallows the error, this goes red.
func TestBriefEntrySlugAlone(t *testing.T) {
	proj, env := briefProject(t, "x.sh")
	got := runFixture(t, env, "", "_brief", "s1")
	want := "swarm: no repo: named, and the project " + proj + " is not a git repo\n"
	if got.code != briefNoRepo || got.stdout != "" || got.stderr != want {
		t.Errorf("no git repo: code %d, stdout %q, stderr %q; want %d, nothing, %q", got.code, got.stdout, got.stderr, briefNoRepo, want)
	}
	if err := os.Mkdir(proj+"/.git", 0o755); err != nil {
		t.Fatal(err)
	}
	got = runFixture(t, env, "", "_brief", "s1")
	if got.code != 0 || !strings.Contains(got.stdout, "merge origin/main into your branch") || !strings.Contains(got.stdout, "(this worktree is proj)") {
		t.Errorf("a git project: code %d, stdout %q; want 0 and a brief on main from proj", got.code, got.stdout)
	}
}

// A story whose touches name a .go file gets _go-siblings' answer, run in this process with its stderr
// captured: here it fails (no git repo), so the brief names its first line. If the call's streams are
// not captured or its exit is misread, this goes red.
func TestBriefEntrySiblings(t *testing.T) {
	proj, env := briefProject(t, "a/b.go")
	got := runFixture(t, env, "", "_brief", "s1", proj, "main")
	want := "swarm.sh could not list the stories building beside you in the same Go package (swarm: _go-siblings: "
	if got.code != 0 || !strings.Contains(got.stdout, "\n"+want) || strings.Contains(got.stderr, "_go-siblings") {
		t.Errorf("_brief of a Go story: code %d, stdout %q, stderr %q; want 0, a line starting %q, and none on stderr",
			got.code, got.stdout, got.stderr, want)
	}
}

// Any number of arguments but one or three, or a frame with no project brief field, exits exitUsage
// with one line. If the entry runs on, this goes red.
func TestBriefEntryUsage(t *testing.T) {
	proj, env := briefProject(t, "x.sh")
	for _, c := range []struct {
		name string
		env  []string
		args []string
		want string
	}{
		{"no arguments", env, nil, "swarm: _brief takes <slug> [<src> <base>], and was given 0 argument(s)\n"},
		{"two arguments", env, []string{"s1", proj}, "swarm: _brief takes <slug> [<src> <base>], and was given 2 argument(s)\n"},
		{"no project brief field", env[:len(env)-1], []string{"s1", proj, "main"},
			"swarm: _brief: SWARMDEV_PROJECT_BRIEF is unset: every frame sets it, so run this entry through bin/swarm.sh\n"},
	} {
		got := runFixture(t, c.env, "", append([]string{"_brief"}, c.args...)...)
		if got.code != exitUsage || got.stdout != "" || got.stderr != c.want {
			t.Errorf("%s: code %d, stdout %q, stderr %q; want %d, nothing, %q", c.name, got.code, got.stdout, got.stderr, exitUsage, c.want)
		}
	}
}

// The rows the review agent's and conductor's briefs and the goals run through _rule:
// each prints its rule's text from the frame's settings and exits 0. If a row reads the wrong setting
// or argument, this goes red.
func TestBriefSharedRules(t *testing.T) {
	env := []string{"SWARMDEV_HOME=/plugin", "SWARMDEV_PROJECT=/proj", "SWARMDEV_BOARD=/proj/docs",
		"SWARMDEV_CFG_sign_commits=true"}
	off := []string{"SWARMDEV_HOME=/plugin", "SWARMDEV_PROJECT=/proj", "SWARMDEV_BOARD=/proj/docs", "SWARMDEV_CFG_sign_commits=false"}
	for _, c := range []struct {
		name string
		env  []string
		args []string
		want string
	}{
		{"guard-rule", env, []string{"guard-rule", "`w`"}, brief.GuardRule("`w`")},
		{"sign-rule on", env, []string{"sign-rule"}, "Sign every commit and merge with -S. If signing fails, stop and report that you are blocked; never commit unsigned.\n"},
		{"sign-rule off", off, []string{"sign-rule"}, ""},
		{"reply-sentence", env, []string{"reply-sentence"}, brief.ReplySentence()},
	} {
		got := runFixture(t, c.env, "", append([]string{"_rule"}, c.args...)...)
		if got.code != 0 || got.stdout != c.want || got.stderr != "" || len(got.writes) != 0 {
			t.Errorf("%s: code %d, stdout %q, stderr %q, writes %v; want 0, %q, nothing, none", c.name, got.code, got.stdout, got.stderr, got.writes, c.want)
		}
	}
	if !strings.Contains(brief.GuardRule("`w`"), "Wait with `w`, in the background") {
		t.Errorf("GuardRule does not carry its waits: %q", brief.GuardRule("`w`"))
	}
}
