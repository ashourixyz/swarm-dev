package main

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// writeConfig writes text as a .claude.json in a new folder and returns its path.
func writeConfig(t *testing.T, text string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), ".claude.json")
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// trustedRefusal is the line _require-trusted dies with for root, written out here, not taken from
// trusted.go, so a change there goes red.
func trustedRefusal(root string) string {
	return "Claude Code does not trust " + root + " yet, so the agent would stall on its trust prompt. Run claude in " +
		root + " once, accept the prompt, then try again."
}

// trustedTrees makes, under a new physical temp folder, a repo with a linked worktree and a folder
// under no git with a subfolder, and returns that folder. GIT_CEILING_DIRECTORIES stops git's search
// at it.
func trustedTrees(t *testing.T) string {
	t.Helper()
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CEILING_DIRECTORIES", base)
	for _, d := range []string{"repo", "plain/sub"} {
		if err := os.MkdirAll(filepath.Join(base, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, args := range [][]string{{"init", "-q"}, {"commit", "-q", "--allow-empty", "-m", "init"},
		{"worktree", "add", "-q", filepath.Join(base, "repo-wt"), "-b", "story"}} {
		res, err := git.Repo{}.Run(iface.GitCall{Dir: filepath.Join(base, "repo"), Bound: 30 * time.Second,
			Env: []string{"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1"},
			Args: append([]string{"-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false",
				"-c", "init.defaultBranch=main"}, args...)})
		if err != nil || res.Code != 0 || res.TimedOut {
			t.Fatalf("git %q: %v %+v", args, err, res)
		}
	}
	return base
}

// If the entry stops finding the root from <cwd> (a worktree keyed on itself, a git root whose
// ancestor covers it, a folder outside git no ancestor covers), stops reading <config> through the
// store, or changes its refusal line, a row goes red. A run that goes ahead prints nothing and writes
// no file; a refusal prints the line and the die file takes it, as die() wrote it.
func TestRequireTrustedDecides(t *testing.T) {
	base := trustedTrees(t)
	repo, plain := filepath.Join(base, "repo"), filepath.Join(base, "plain")
	trustRepo := writeConfig(t, `{"projects": {"`+repo+`": {"hasTrustDialogAccepted": true}}}`)
	trustBase := writeConfig(t, `{"projects": {"`+base+`": {"hasTrustDialogAccepted": true}}}`)
	trustPlain := writeConfig(t, `{"projects": {"`+plain+`": {"hasTrustDialogAccepted": true}}}`)
	for _, c := range []struct {
		name, cwd, config, refused string
	}{
		{"a trusted repo", repo, trustRepo, ""},
		{"a linked worktree: its main checkout's trust covers it", filepath.Join(base, "repo-wt"), trustRepo, ""},
		{"a git root: a trusted ancestor does not cover it", filepath.Join(base, "repo-wt"), trustBase, repo},
		{"outside git, a trusted ancestor covers it", filepath.Join(plain, "sub"), trustPlain, ""},
		{"outside git, no entry: refused", filepath.Join(plain, "sub"), trustRepo, filepath.Join(plain, "sub")},
		{"no file: the start goes ahead", plain, filepath.Join(t.TempDir(), "none"), ""},
		{"not JSON: the start goes ahead", plain, writeConfig(t, `{"projects": {`), ""},
		{"projects not an object: refused", plain, writeConfig(t, `{"projects": []}`), plain},
	} {
		die := filepath.Join(t.TempDir(), "die")
		got := runFixture(t, handoff(die, ""), "", "_require-trusted", c.cwd, c.config)
		want, stderr, writes := 0, "", 0
		if c.refused != "" {
			want, stderr, writes = 1, "swarm: "+trustedRefusal(c.refused)+"\n", 1
		}
		if got.code != want || got.stdout != "" || got.stderr != stderr || len(got.writes) != writes {
			t.Errorf("%s: _require-trusted %s %s: code %d, stdout %q, stderr %q, writes %v; want %d, nothing, %q, %d write(s)",
				c.name, c.cwd, c.config, got.code, got.stdout, got.stderr, got.writes, want, stderr, writes)
		}
		if c.refused != "" {
			if b, err := os.ReadFile(die); err != nil || string(b) != trustedRefusal(c.refused)+"\n" {
				t.Errorf("%s: the die file holds %q (%v); want the refusal line", c.name, b, err)
			}
		}
	}
}

// If the entry decides on a root it could not find, rather than dying, a missing folder goes ahead
// or is refused with the trust line: this goes red.
func TestRequireTrustedMissingFolder(t *testing.T) {
	base := trustedTrees(t)
	gone := filepath.Join(base, "gone")
	got := runFixture(t, handoff("", ""), "", "_require-trusted", gone, writeConfig(t, `{"projects": {}}`))
	want := "swarm: cannot find the folder Claude Code would trust for " + gone + ": " + gone + ": not a folder\n"
	if got.code != 1 || got.stdout != "" || got.stderr != want {
		t.Errorf("_require-trusted %s: code %d, stdout %q, stderr %q; want 1, nothing, %q", gone, got.code, got.stdout, got.stderr, want)
	}
}

// If the entry runs with a wrong number of arguments (bash calling it wrong, or a by-hand run), it
// must stop in one line with exitUsage rather than guess: dropping the check, or exiting 0 or 1 in its
// place, goes red. The die file takes the line, as die() writes it.
func TestRequireTrustedArgumentCount(t *testing.T) {
	die := filepath.Join(t.TempDir(), "die")
	config := writeConfig(t, `{"projects": {}}`)
	for _, args := range [][]string{{}, {"/w"}, {"/w", config, ""}} {
		got := runFixture(t, handoff(die, ""), "", append([]string{"_require-trusted"}, args...)...)
		// Written out here, not taken from trusted.go, so a change there goes red.
		line := "_require-trusted takes <cwd> <config>, and was given " + strconv.Itoa(len(args)) + " argument(s)"
		if got.code != exitUsage || got.stdout != "" || got.stderr != "swarm: "+line+"\n" {
			t.Errorf("_require-trusted %q: code %d, stdout %q, stderr %q; want %d, nothing, %q",
				args, got.code, got.stdout, got.stderr, exitUsage, "swarm: "+line+"\n")
		}
		if b, err := os.ReadFile(die); err != nil || string(b) != line+"\n" {
			t.Errorf("_require-trusted %q: the die file holds %q (%v); want %q", args, b, err, line+"\n")
		}
	}
}

// If the entry loses needsFrame, a run by hand outside bin/swarm.sh decides with no frame: this goes
// red. It also runs main() itself with the real store and git, so the wiring to them is covered.
func TestRequireTrustedThroughMain(t *testing.T) {
	base := trustedTrees(t)
	repo, plain := filepath.Join(base, "repo"), filepath.Join(base, "plain")
	config := writeConfig(t, `{"projects": {"`+repo+`": {"hasTrustDialogAccepted": true}}}`)
	frame := []string{"SWARMDEV_PROJECT=/proj"}
	for _, c := range []struct {
		name   string
		env    []string
		cwd    string
		code   int
		stderr string
	}{
		{"trusted", frame, filepath.Join(base, "repo-wt"), 0, ""},
		{"refused", frame, plain, 1, "swarm: " + trustedRefusal(plain) + "\n"},
		{"no frame and no plugin root", nil, repo, 1, "swarm: SWARMDEV_HOME is not set, so the plugin's folder is not known: run _require-trusted through bin/swarm.sh\n"},
	} {
		code, stdout, stderr := runMain(t, c.env, "", "_require-trusted", c.cwd, config)
		if code != c.code || stdout != "" || stderr != c.stderr {
			t.Errorf("main() _require-trusted, %s: code %d, stdout %q, stderr %q; want %d, nothing, %q",
				c.name, code, stdout, stderr, c.code, c.stderr)
		}
	}
}
