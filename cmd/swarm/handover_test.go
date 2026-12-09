package main

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// handoverFixture is an empty out folder and the six other arguments _handover takes, over a project
// with a .swarm/ that holds a record and a pane record, the board in the project's repo.
func handoverFixture(t *testing.T) (out string, rest []string) {
	t.Helper()
	root := t.TempDir()
	out, proj := filepath.Join(root, "out"), filepath.Join(root, "proj")
	for _, d := range []string{out, filepath.Join(proj, ".swarm", "state")} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	for p, text := range map[string]string{"events.tsv": "e\n", "state/build": "w1:p1 s1\n"} {
		if err := os.WriteFile(filepath.Join(proj, ".swarm", p), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("GIT_CEILING_DIRECTORIES", root)
	return out, []string{filepath.Join(proj, ".swarm"), "", proj, "abc123", "main", proj}
}

// If the entry runs with other than seven arguments, it must stop in one line with handoverFailed
// before it writes anything: dropping the check, or making it a floor, goes red, as the eight-argument
// run would copy .swarm/ and write snapshot.md into the out folder.
func TestHandoverArgumentCount(t *testing.T) {
	for _, n := range []int{6, 8} {
		out, rest := handoverFixture(t)
		args := append([]string{"_handover", out}, rest...) // the seven arguments
		if n < handoverArgs {
			args = args[:n+1]
		} else {
			args = append(args, "extra")
		}
		got := runFixture(t, handoff("", ""), "", args...)
		// Written out here, not taken from handover.go, so a change there goes red.
		want := "swarm: _handover takes <out> <swarm> <memory> <checkout> <commit> <branch> <project>, and was given " +
			strconv.Itoa(n) + " argument(s)\n"
		left, err := os.ReadDir(out)
		if err != nil {
			t.Fatal(err)
		}
		if got.code != 1 || got.stdout != "" || got.stderr != want || len(left) != 0 {
			t.Errorf("_handover with %d arguments: code %d, stdout %q, stderr %q, out holds %d entries; want 1, nothing, %q, none",
				n, got.code, got.stdout, got.stderr, len(left), want)
		}
	}
}

// If the entry stops reading HANDOVER_PRS, HANDOVER_AGENTS or the clock, passes its arguments in
// another order, or drops Write's line, this goes red: snapshot.md names the time, the checkout, the
// commit and branch, the PR and this project's agent, and the line names the out folder.
func TestHandoverWrites(t *testing.T) {
	out, rest := handoverFixture(t)
	if err := os.WriteFile(filepath.Join(out, "board.patch"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SWARM_DASH_NOW", "1767323045")
	t.Setenv("HANDOVER_PRS", `[{"number":7,"title":"Add s1","headRefName":"story/s1","isDraft":true,"url":"https://github.com/o/r/pull/7"}]`)
	t.Setenv("HANDOVER_AGENTS", `{"result":{"agents":[{"name":"s1","pane_id":"w1:p1"},{"name":"other","pane_id":"w9:p9"}]}}`)
	got := runFixture(t, handoff("", ""), "", append([]string{"_handover", out}, rest...)...)
	line := "handover: wrote " + out + " (swarm/, board.patch, snapshot.md, RESTORE.md); 0 session logs left out, 1 paths skipped\n"
	if got.code != 0 || got.stdout != line || got.stderr != "" {
		t.Fatalf("_handover: code %d, stdout %q, stderr %q; want 0, %q, nothing", got.code, got.stdout, got.stderr, line)
	}
	snapshot, err := os.ReadFile(filepath.Join(out, "snapshot.md"))
	if err != nil {
		t.Fatal(err)
	}
	want := "# Snapshot\n\nTaken 2026-01-02 03:04 UTC from " + rest[2] + ", at commit abc123 on main.\n\n## Open PRs\n\n" +
		"- #7 Add s1 (story/s1, draft) https://github.com/o/r/pull/7\n\n## Agents\n\n- s1, pane w1:p1\n"
	if string(snapshot) != want {
		t.Errorf("snapshot.md:\n%s\nwant:\n%s", snapshot, want)
	}
	if copied, err := os.ReadFile(filepath.Join(out, "swarm", "events.tsv")); err != nil || !strings.HasPrefix(string(copied), "e") {
		t.Errorf("swarm/events.tsv: %q, %v; want the record copied", copied, err)
	}
}

// If a failure's line quotes the value herdr or gh gave, it can print a field the notes leave out,
// such as an agent's session id: an agent list that is one object, not a list, must stop with a
// fixed line and no snapshot.md.
func TestHandoverFailureQuotesNoValue(t *testing.T) {
	out, rest := handoverFixture(t)
	if err := os.WriteFile(filepath.Join(out, "board.patch"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HANDOVER_AGENTS", `{"result":{"agents":{"name":"s1","pane_id":"w1:p1","session_id":"sid-not-for-stderr"}}}`)
	got := runFixture(t, handoff("", ""), "", append([]string{"_handover", out}, rest...)...)
	want := "swarm: _handover: handover cannot write a note from this: a loop over a value that is no list\n"
	_, err := os.Stat(filepath.Join(out, "snapshot.md"))
	if got.code != 1 || got.stdout != "" || got.stderr != want || err == nil {
		t.Errorf("_handover with an agent object: code %d, stdout %q, stderr %q, snapshot.md stat %v; want 1, nothing, %q, none",
			got.code, got.stdout, got.stderr, err, want)
	}
}
