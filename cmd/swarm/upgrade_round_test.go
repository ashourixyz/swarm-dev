package main

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/upgraderound"
)

// upgradeRoundFrame is a frame whose board is board.
func upgradeRoundFrame(board string) []string {
	return []string{"SWARMDEV_HOME=/plugin", "SWARMDEV_PROJECT=" + filepath.Dir(board), "SWARMDEV_BOARD=" + board}
}

// If the stories form dropped a story, kept the README, gave a story with no epic none, read the
// epic with its line end, or printed out of the board's order, this goes red. It writes no file.
func TestUpgradeRoundStoriesTable(t *testing.T) {
	board := filepath.Join(t.TempDir(), "docs")
	stories := map[string]string{
		"b1.md":     "---\nkind: code\nepic: e\n---\n\n# b1\n",
		"a0.md":     "---\nkind: code\n---\n\n# a0\n",
		"README.md": "# stories\nepic: no\n",
	}
	if err := os.MkdirAll(filepath.Join(board, "stories"), 0o700); err != nil {
		t.Fatal(err)
	}
	for name, text := range stories {
		if err := os.WriteFile(filepath.Join(board, "stories", name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	got := runFixture(t, upgradeRoundFrame(board), "", "_upgrade-round", "stories")
	want := "a0\ta0\treview-a0\tbacklog\nb1\tb1\treview-b1\te\n"
	if got.code != 0 || got.stdout != want || got.stderr != "" || len(got.writes) != 0 {
		t.Errorf("code %d, stdout %q, stderr %q, writes %v; want 0 and %q", got.code, got.stdout, got.stderr, got.writes, want)
	}
}

// If the unanswered form gave up on the first unknown read, kept no time or count, gave up an old
// time with too few reads, never gave up once both had passed, or took a name that reaches outside
// the run's folder, a step goes red.
func TestUpgradeRoundUnansweredBound(t *testing.T) {
	dir := t.TempDir()
	mark := filepath.Join(dir, "unanswered-b2")
	const round = "1000"
	first := runFixture(t, upgradeRoundFrame("/proj/docs"), "", "_upgrade-round", "unanswered", dir, "b2", round)
	held, err := os.ReadFile(mark)
	if first.code != 0 || first.stdout != "" || err != nil {
		t.Fatalf("first read: code %d, stdout %q, mark %q (%v); want 0, nothing and a time", first.code, first.stdout, held, err)
	}
	again := runFixture(t, upgradeRoundFrame("/proj/docs"), "", "_upgrade-round", "unanswered", dir, "b2", round)
	if again.code != 0 || again.stdout != "" {
		t.Errorf("within the bound: code %d, stdout %q; want 0 and nothing", again.code, again.stdout)
	}
	if held, _ := os.ReadFile(mark); !strings.HasSuffix(string(held), " 2\n") {
		t.Errorf("after two reads the mark is %q; want its time and 2", held)
	}
	old := strconv.FormatInt(time.Now().Add(-time.Duration(upgraderound.UnansweredRounds+1)*time.Second).UnixMilli(), 10)
	if err := os.WriteFile(mark, []byte(old+" 2\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	few := runFixture(t, upgradeRoundFrame("/proj/docs"), "", "_upgrade-round", "unanswered", dir, "b2", round)
	if few.code != 0 || few.stdout != "" {
		t.Errorf("past the time, three reads: code %d, stdout %q; want 0 and nothing", few.code, few.stdout)
	}
	if err := os.WriteFile(mark, []byte(old+" 4\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	over := runFixture(t, upgradeRoundFrame("/proj/docs"), "", "_upgrade-round", "unanswered", dir, "b2", round)
	if over.code != 0 || !strings.HasPrefix(over.stdout, "its state read gave no answer 5 times in a row, over ") {
		t.Errorf("past the bound: code %d, stdout %q; want 0 and the reason", over.code, over.stdout)
	}
	for _, args := range [][]string{
		{"unanswered", dir, "../b2", round},
		{"unanswered", dir, "b2", "0"},
		{"unanswered", dir, "b2"},
		{"stories", "extra"},
		{},
	} {
		got := runFixture(t, upgradeRoundFrame("/proj/docs"), "", append([]string{"_upgrade-round"}, args...)...)
		if got.code != exitUsage || !strings.Contains(got.stderr, upgradeRoundUsage) {
			t.Errorf("%q: code %d, stderr %q; want %d and the usage", args, got.code, got.stderr, exitUsage)
		}
	}
}

// If the gone form listed an agent whose story is on the board, missed one whose story left, skipped
// a conductor of an epic that has a file, or ran with no stories folder (so every agent read as
// gone), this goes red. It writes no file.
func TestUpgradeRoundGone(t *testing.T) {
	root := t.TempDir()
	board := filepath.Join(root, "docs")
	for dir, files := range map[string][]string{"stories": {"b1.md", "README.md"}, "epics": {"e.md", "README.md"}} {
		if err := os.MkdirAll(filepath.Join(board, dir), 0o700); err != nil {
			t.Fatal(err)
		}
		for _, f := range files {
			if err := os.WriteFile(filepath.Join(board, dir, f), []byte("---\nepic: e\n---\n"), 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
	table := filepath.Join(root, "stories")
	list := filepath.Join(root, "list")
	if err := os.WriteFile(table, []byte("b1\tb1\treview-b1\te\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	agents := "conduct-e\tw:c\tconduct\told\nb1\tw:b1\tcode\told\nb3\tw:b3\tcode\told\n" +
		"review-b1\tw:r1\treview\told\nreview-b3\tw:r3\treview\told\nconduct-gone\tw:cg\tconduct\told\n" +
		"conduct-backlog-p-1\tw:cb\tconduct\told\nplanner\tw:p\thld\told\n"
	if err := os.WriteFile(list, []byte(agents), 0o600); err != nil {
		t.Fatal(err)
	}
	frame := append(upgradeRoundFrame(board), "SWARMDEV_BUILDER_ROLES=code docs verify")
	got := runFixture(t, frame, "", "_upgrade-round", "gone", list, table, "conduct-backlog-p-1")
	want := "b3\nreview-b3\nconduct-gone\n"
	if got.code != 0 || got.stdout != want || got.stderr != "" || len(got.writes) != 0 {
		t.Errorf("code %d, stdout %q, stderr %q, writes %v; want 0 and %q", got.code, got.stdout, got.stderr, got.writes, want)
	}
	// A board with no epics folder holds no epic files; a story naming epic e still keeps conduct-e.
	if err := os.RemoveAll(filepath.Join(board, "epics")); err != nil {
		t.Fatal(err)
	}
	if noEpics := runFixture(t, frame, "", "_upgrade-round", "gone", list, table, "conduct-backlog-p-1"); noEpics.code != 0 || noEpics.stdout != want {
		t.Errorf("no epics folder: code %d, stdout %q; want 0 and %q", noEpics.code, noEpics.stdout, want)
	}
	// An epics path that is no folder cannot be read: a conductor is not called gone for it.
	if err := os.WriteFile(filepath.Join(board, "epics"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	unread := runFixture(t, frame, "", "_upgrade-round", "gone", list, table, "conduct-backlog-p-1")
	if unread.code != 1 || unread.stdout != "" || unread.stderr == "" {
		t.Errorf("unreadable epics: code %d, stdout %q, stderr %q; want 1, nothing and a line", unread.code, unread.stdout, unread.stderr)
	}
	if err := os.RemoveAll(filepath.Join(board, "stories")); err != nil {
		t.Fatal(err)
	}
	none := runFixture(t, frame, "", "_upgrade-round", "gone", list, table, "conduct-backlog-p-1")
	if none.code != 1 || none.stdout != "" || none.stderr == "" {
		t.Errorf("no stories folder: code %d, stdout %q, stderr %q; want 1, nothing and a line", none.code, none.stdout, none.stderr)
	}
}
