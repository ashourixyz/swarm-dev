package main

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// leadPRFrame is a frame as bin/swarm.sh hands it over for proj, with the merge setting given.
func leadPRFrame(proj, merge string) []string {
	return []string{
		"SWARMDEV_HOME=/plugin", "SWARMDEV_PROJECT=" + proj, "SWARMDEV_BOARD=" + proj + "/docs",
		"SWARMDEV_CFG_merge=" + merge, "SWARMDEV_SRC_merge=config",
	}
}

const leadPRURL = "https://github.com/o/r/pull/7"

// leadBoard is a project whose board holds story s with prs: as given (none when empty), epic e
// with no prs:, and a stories README that names the URL, which no lookup may read as an item.
func leadBoard(t *testing.T, prs string) (proj string) {
	t.Helper()
	proj = t.TempDir()
	for _, d := range []string{"docs/stories", "docs/epics"} {
		if err := os.MkdirAll(filepath.Join(proj, d), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	story := "---\nstatus: review\n"
	if prs != "" {
		story += "prs: " + prs + "\n"
	}
	files := map[string]string{
		"docs/stories/s.md":      story + "---\n\n# s\n",
		"docs/stories/README.md": "---\nprs: " + leadPRURL + "\n---\n",
		"docs/epics/e.md":        "---\nstatus: active\n---\n\n# e\n",
	}
	for p, body := range files {
		if err := os.WriteFile(filepath.Join(proj, p), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return proj
}

// If _lead-pr stops reading the board's prs: lines (or reads a README as an item), stops passing the
// frame's merge setting, prints the wrong line, or exits with a code bash reads otherwise (0 to go
// on, leadPRRefused to refuse), a row goes red. It writes no file.
func TestLeadPRForms(t *testing.T) {
	for _, c := range []struct {
		name, prs, merge, head string
		code                   int
		stdout                 string
	}{
		{"a lead PR no item lists", "", "agent", "lead/x", 0,
			"lead PR: no story or epic lists " + leadPRURL + ", so it merges as the lead's own\n"},
		{"listed by story s", "https://github.com/o/r/pull/1 " + leadPRURL, "agent", "lead/x", leadPRRefused,
			"--lead: story s lists " + leadPRURL + " on its prs: line, so it merges as that item's: run swarm.sh merge " + leadPRURL + " without --lead\n"},
		{"merge = human", "", "human", "lead/x", leadPRRefused,
			"--lead: " + leadPRURL + " waits on the user's merge (merge = human, and a PR outside every story is under no HLD that grants merge)\n"},
		{"a builder's branch", "", "agent", "story/s", leadPRRefused,
			"--lead: " + leadPRURL + " is on story/s, a builder's branch, not the lead's: run swarm.sh review s " + leadPRURL + ", then swarm.sh merge " + leadPRURL + "\n"},
	} {
		proj := leadBoard(t, c.prs)
		got := runFixture(t, leadPRFrame(proj, c.merge), "", "_lead-pr", leadPRURL, c.head)
		if got.code != c.code || got.stdout != c.stdout || got.stderr != "" || len(got.writes) != 0 {
			t.Errorf("%s: code %d, stdout %q, stderr %q, writes %v; want %d, %q and nothing else",
				c.name, got.code, got.stdout, got.stderr, got.writes, c.code, c.stdout)
		}
	}
}

// If the state file's prs: stops counting (bash's fm reads it first), a PR a story lists only there
// would merge as the lead's own, and this goes red.
func TestLeadPRReadsState(t *testing.T) {
	proj := leadBoard(t, "")
	state := filepath.Join(proj, ".swarm/board-state/stories")
	if err := os.MkdirAll(state, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(state, "s"), []byte("prs: "+leadPRURL+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	got := runFixture(t, leadPRFrame(proj, "agent"), "", "_lead-pr", leadPRURL, "lead/x")
	if got.code != leadPRRefused {
		t.Errorf("code %d, stdout %q; want %d, a refusal naming story s", got.code, got.stdout, leadPRRefused)
	}
}

// If an item that cannot be read is skipped, merge could take a PR that item lists as the lead's own:
// it must exit 1 with nothing on stdout, which bash reads as a refusal.
func TestLeadPRUnreadableItem(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads a file of mode 000")
	}
	proj := leadBoard(t, "")
	if err := os.Chmod(filepath.Join(proj, "docs/epics/e.md"), 0); err != nil {
		t.Fatal(err)
	}
	got := runFixture(t, leadPRFrame(proj, "agent"), "", "_lead-pr", leadPRURL, "lead/x")
	if got.code != 1 || got.stdout != "" || got.stderr == "" {
		t.Errorf("code %d, stdout %q, stderr %q; want 1, nothing, a reason", got.code, got.stdout, got.stderr)
	}
}

// If the entry runs with arguments bash never gives, it must stop with exitUsage, never 0 (go on).
func TestLeadPRArguments(t *testing.T) {
	for _, args := range [][]string{{}, {leadPRURL}, {leadPRURL, "x", "y"}} {
		got := runFixture(t, leadPRFrame(t.TempDir(), "agent"), "", append([]string{"_lead-pr"}, args...)...)
		line := "swarm: _lead-pr takes <pr-url> <head branch>, and was given " + strconv.Itoa(len(args)) + " argument(s)\n"
		if got.code != exitUsage || got.stdout != "" || got.stderr != line {
			t.Errorf("_lead-pr %q: code %d, stdout %q, stderr %q; want %d, nothing, %q", args, got.code, got.stdout, got.stderr, exitUsage, line)
		}
	}
}

// If leadPRListed matched a prs: URL by its text alone, a story that lists the PR under the repo's old
// owner would not count, and the PR would merge as the lead's own. If it read a gh that cannot name the
// repo as another repo, so would one whose repo it does not know. GitHub names old/r o/r, and fork/r itself.
func TestLeadPRMovedRepo(t *testing.T) {
	bin := t.TempDir()
	writeExecutable(t, filepath.Join(bin, "gh"), `#!/bin/sh
case "$2" in repos/old/r|repos/o/r) echo O/r ;; repos/fork/r) echo fork/r ;; *) exit 1 ;; esac
`)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	for _, c := range []struct {
		owner          string
		code           int
		stdout, stderr string
	}{
		{"old", leadPRRefused, "--lead: story s lists " + leadPRURL, ""},
		{"fork", 0, "lead PR: no story or epic lists " + leadPRURL, ""},
		{"gone", 1, "", "gh cannot say which repo gone/r is now"},
	} {
		proj := leadBoard(t, "https://github.com/"+c.owner+"/r/pull/7")
		got := runFixture(t, leadPRFrame(proj, "agent"), "", "_lead-pr", leadPRURL, "lead/x")
		if got.code != c.code || !strings.HasPrefix(got.stdout, c.stdout) || !strings.Contains(got.stderr, c.stderr) {
			t.Errorf("%s/r: code %d, stdout %q, stderr %q; want %d, %q, %q", c.owner, got.code, got.stdout, got.stderr, c.code, c.stdout, c.stderr)
		}
	}
}
