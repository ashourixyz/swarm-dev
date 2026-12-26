package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// logFindingFrame is a frame whose findings log is under a new project's missing .swarm folder.
func logFindingFrame(t *testing.T) ([]string, string) {
	t.Helper()
	p := t.TempDir()
	log := filepath.Join(p, ".swarm", "findings.tsv")
	return []string{"SWARMDEV_PROJECT=" + p, "SWARMDEV_FINDINGS_LOG=" + log, "SWARMDEV_FINDING_REVIEWERS=codex lead",
		"SWARMDEV_FINDING_KIND_RE=^[a-z0-9]+(-[a-z0-9]+)*$", "SWARMDEV_FINDING_KIND_MAX=32"}, log
}

// If log-finding stops appending its row to the frame's findings log (making .swarm), prints anything
// but the recorded: line, writes on a refusal or reads the kind rule from anywhere but the frame, this
// goes red.
func TestLogFinding(t *testing.T) {
	t.Setenv("SWARM_DASH_NOW", "1797379200") // 2026-12-16 at midnight UTC
	t.Setenv("TZ", "UTC")
	env, log := logFindingFrame(t)
	got := runFixture(t, env, "", "log-finding", "--reviewer", "codex", "--declined", "nit", "k", "o/r#1", "a", "line")
	if got.code != 0 || got.stdout != "recorded k (declined)\n" || got.stderr != "" {
		t.Fatalf("log-finding: code %d, stdout %q, stderr %q; want 0 and the recorded: line", got.code, got.stdout, got.stderr)
	}
	b, err := os.ReadFile(log)
	if want := "2026-12-16\tk\to/r#1\ta line\tdeclined\tcodex\tnit\n"; err != nil || string(b) != want {
		t.Errorf("findings.tsv: %q (%v), want %q", b, err, want)
	}
	got = runFixture(t, append(env, "SWARMDEV_FINDING_KIND_MAX=1"), "", "log-finding", "k-2", "o/r#1", "t")
	if got.code != 1 || !strings.Contains(got.stderr, "swarm: kind 'k-2' must be short kebab-case (1 characters at most)") {
		t.Errorf("a kind over the frame's most: code %d, stderr %q; want 1 and the kind refusal", got.code, got.stderr)
	}
	if b2, _ := os.ReadFile(log); string(b2) != string(b) {
		t.Errorf("a refusal wrote the log: %q", b2)
	}
	if got := runFixture(t, env[:4], "", "log-finding", "k", "o/r#1", "t"); got.code != 1 || !strings.Contains(got.stderr, "SWARMDEV_FINDING_KIND_MAX is unset") {
		t.Errorf("no kind most in the frame: code %d, stderr %q; want 1 and the unset line", got.code, got.stderr)
	}
}

// If _finding-flags prints anything but the outcome and the words the flags took, main's events line
// takes the wrong command or target: this goes red. It needs no frame.
func TestLogFindingFlags(t *testing.T) {
	for args, want := range map[string]string{
		"k o/r#1 t": "fixed 0\n",
		"--reviewer codex --declined nit k o/r#1": "declined 4\n",
		"--filed --round 2 k":                     "filed 3\n",
		"--declined --reviewer codex k":           "declined 3\n",
		"--stale why --round 2 k":                 "stale 4\n",
	} {
		got := runFixture(t, nil, "", append([]string{"_finding-flags"}, strings.Fields(args)...)...)
		if got.code != 0 || got.stdout != want || got.stderr != "" {
			t.Errorf("_finding-flags %s: code %d, stdout %q, stderr %q; want 0 and %q", args, got.code, got.stdout, got.stderr, want)
		}
	}
}
