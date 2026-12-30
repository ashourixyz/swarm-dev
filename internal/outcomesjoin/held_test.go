package outcomesjoin

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/gh"
	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/ghcache"
	"github.com/redscaresu/swarm-dev/internal/report"
)

// heldLongEpic is an epic whose conductor's name is past report.AgentNameMax, so the name is cut.
const heldLongEpic = "a-long-epic-whose-conductor-name-is-cut"

// If a run's end were looked up by the conductor's uncut name, the long epic's run would never end; if a
// refused conduct started a run, e1's wait would count from it; if a kept line (a close that kept an
// unreviewed PR) handed its PR over, the PR would have a review.
func TestHeldEventLines(t *testing.T) {
	line := func(m int, cmd, target, outcome string) string {
		return strings.Join([]string{waitAt(m), cmd, target, "w:1", outcome}, "\t") + "\n"
	}
	rows := EventRows([]byte(line(0, "conduct", heldLongEpic, "ok") + line(0, "conduct", "e1", "ok") + line(1, "unblock", "s", "ok") +
		line(10, "close", "conduct-"+heldLongEpic, "ok") + line(15, "conduct", "e1", "conduct-e1 is still working") +
		line(16, "kept", "s", "ok ("+reviewPR1+"; not green, not reviewed)")))
	w := NewWaits(statStore{}, eventsPath, backlogName)
	w.ReadOKLines(rows)
	for epic, want := range map[string]string{heldLongEpic: "0", "e1": "19"} {
		if got := w.Held("s", epic, waitAt(20)); got != want {
			t.Errorf("Held(s, %s) = %q; want %q", epic, got, want)
		}
	}
	if got := NamedReviews(rows, nil); len(got) != 0 {
		t.Errorf("NamedReviews over a kept line = %v; want none", got)
	}
}

// The join over a real board repo whose user turned diff prefixes off and colour on: a commit readied s at
// 10:05, 15 minutes before its first build. If the board log took the user's diff settings, no ready time
// would read and both waits would be empty; if a retry held a wait of its own, its row would have one.
func TestHeldBoardUnderUserDiffSettings(t *testing.T) {
	zoneForTests(t)
	for k, v := range map[string]string{nowVar: joinNow, reviewersVar: joinReviewers, cacheVar: "", freshVar: "",
		"GIT_CONFIG_GLOBAL": os.DevNull, "GIT_CONFIG_NOSYSTEM": "1", "GIT_COMMITTER_DATE": waitAt(5)} {
		t.Setenv(k, v)
	}
	root := t.TempDir()
	board, events := filepath.Join(root, "docs"), filepath.Join(root, "events.tsv")
	if err := os.MkdirAll(filepath.Join(board, "stories"), 0o755); err != nil {
		t.Fatal(err)
	}
	for path, body := range map[string]string{filepath.Join(board, "stories", "s.md"): "---\nstatus: ready\n---\n",
		events: waitAt(0) + "\tconduct\te1\tw:1\tok\n"} {
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, args := range [][]string{{"init", "-q"}, {"config", "diff.noprefix", "true"}, {"config", "color.ui", "always"}, {"add", "docs"},
		{"-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-m", "ready"}} {
		if out, err := exec.Command("git", append([]string{"-C", root}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %q: %v\n%s", args, err, out)
		}
	}
	files := store.Files{}
	var out, errOut bytes.Buffer
	j := Join{Store: files, Repo: git.Repo{}, Stdout: &out, Stderr: &errOut, Meta: "s\tcode\t\t\te1\t1\n",
		Rework: Rework{GH: &report.GH{Host: gh.Host{}}, Cache: ghcache.Cache{Store: files}, Findings: report.Findings{Store: files}},
		Rows:   joinLines(joinRow("2026-12-01", "s", "1", "-", waitAt(20), ""), joinRow("2026-12-01", "s", "2", "-", waitAt(40), ""))}
	if err := j.Run(Paths{Findings: filepath.Join(root, "findings.tsv"), Board: board, Events: events}); err != nil {
		t.Fatalf("Run: %v, stderr %q", err, errOut.String())
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 3 {
		t.Fatalf("printed %d lines, want the header and two builds:\n%s", len(lines), out.String())
	}
	head := strings.Split(lines[0], "\t")
	for i, want := range []string{"15 15", " "} {
		cells := map[string]string{}
		for c, v := range strings.Split(lines[i+1], "\t") {
			cells[head[c]] = v
		}
		if got := cells["held_min"] + " " + cells["ready_wait_min"]; got != want {
			t.Errorf("build %d: held_min and ready_wait_min are %q; want %q", i+1, got, want)
		}
	}
}

// Findings told at 10:20 with no fix commit before the review of 10:30 hands the PR over: fixing ends there,
// and the wait for the merge starts. If a review stopped ending it, fixing would run on to the commit of 10:50.
func TestHeldFixingEndsAtTheReview(t *testing.T) {
	zoneForTests(t)
	times := []string{"tell:findings=" + at("10:20"), "review=" + at("10:30")}
	got := TimeInState(at("10:00"), at("11:00"), prWith(at("10:10"), "", at("10:50")), times)
	if want := []string{"10", "0", "10", "10", "30"}; !slices.Equal(got, want) {
		t.Errorf("building, ci, review_wait, fixing and merge_wait are %q; want %q", got, want)
	}
}
