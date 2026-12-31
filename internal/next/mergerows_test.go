package next

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

const (
	mergeRowsTestURL  = "https://github.com/o/r/pull/"
	mergeRowsTestCost = " (costs money)"
)

// TestMergeRowsBash runs ProtectedHolds and MergeRows over record.sh's two waiting projects, as
// waiting_on_user ran merge_rows there with merge = human and no grant, and checks each item's rows
// are the bash's: the rows, their tags and their order, with the holds read from the board-state files
// and with the holds given. The costs tag is the bash's for these boards: rev-money alone has
// costs: money. If the Go drifts from merge_rows or protected_holds (a held PR left on the untagged
// row, a dropped-lines entry tagged as a protected path, a hold on a PR the item does not list), a row
// goes red.
func TestMergeRowsBash(t *testing.T) {
	rows := waitTestRows(t)
	answers := map[string]string{}
	for _, c := range rows {
		answers[c.project+"\t"+c.fn+"\t"+c.arg] = c.want
	}
	n := 0
	for _, project := range []string{readyTestOut, readyTestIn} {
		var calls waitTestCalls
		r := waitTestProject(t, project, answers, &calls).Graph.Reader
		read, err := ProtectedHolds(ProtectedHoldsDeps{Store: r.Store, Board: r.Board, ProjectDir: r.ProjectDir,
			Held: r.ProjectDir + "/.swarm/lead/held"}, false)
		if err != nil {
			t.Fatalf("%s: ProtectedHolds: %v", project, err)
		}
		for _, c := range rows {
			if c.project != project || c.fn != waitFnMergeRows {
				continue
			}
			rel, arg, _ := strings.Cut(c.arg, waitTestArgSep)
			holds := strings.TrimRight(read, "\n")
			if h, given := strings.CutPrefix(arg, waitTestGiven); given {
				holds = h
			}
			f := r.Board + "/" + rel
			prs, _, _ := r.FM(f, waitKeyPRs)
			costs, _, _ := r.FM(f, "costs")
			tag := ""
			if strings.TrimSpace(string(costs)) == "money" {
				tag = mergeRowsTestCost
			}
			name := readySlug(f)
			if strings.HasPrefix(rel, readyEpics+"/") {
				name = waitEpicName + name
			}
			got := strings.Join(MergeRows(strings.TrimRight(string(prs), "\n"), name, holds, tag, false), "\n")
			if got != c.want {
				t.Errorf("%s merge_rows %q:\ngot  %q\nwant %q", project, c.arg, got, c.want)
			}
			n++
		}
	}
	if n == 0 {
		t.Fatal("expected.tsv has no merge_rows rows")
	}
}

// TestMergeRowsSelf checks the rows of an item whose PRs the swarm merges (merge = agent, or an HLD
// that grants merge): a PR merge holds for the user (a protected path, dropped base lines, a required review) or one that
// costs money keeps its row and tag, and every other PR has none. With self false the same item lists
// every PR, as merge_rows did. If MergeRows prints "awaiting your merge" for a PR the swarm merges, or
// drops one the user must merge, this goes red.
func TestMergeRowsSelf(t *testing.T) {
	u := func(n string) string { return mergeRowsTestURL + n }
	holds := u("2") + " bin/swarm.sh\n" + u("5") + " dropped base lines: 2, first a.sh: x\n" + u("6") + " dropped base lines unchecked: no base\n" +
		u("8") + " the repo requires an approving review"
	cases := []struct {
		name, prs, holds, tag string
		self                  bool
		want                  []string
	}{
		{"plain, merge = human", u("1"), "", "", false, []string{"  awaiting your merge: s " + u("1")}},
		{"plain, the swarm merges", u("1"), "", "", true, nil},
		{"plain, holds given, the swarm merges", u("1"), holds, "", true, nil},
		{"costs money, the swarm merges", u("1"), "", mergeRowsTestCost, true, []string{"  awaiting your merge (costs money): s " + u("1")}},
		{"protected path, the swarm merges", u("2") + " " + u("3"), holds, "", true, []string{"  awaiting your merge (protected path): s " + u("2")}},
		{"dropped base lines, the swarm merges", u("5") + " " + u("6") + " " + u("7"), holds, "", true,
			[]string{"  awaiting your merge (dropped base lines): s " + u("5") + " " + u("6")}},
		{"a required review, the swarm merges", u("8") + " " + u("2") + " " + u("7"), holds, "", true,
			[]string{"  awaiting your merge (protected path): s " + u("2"), "  awaiting your merge (review required): s " + u("8")}},
		{"a required review and costs money", u("8"), holds, mergeRowsTestCost, true, []string{"  awaiting your merge (costs money) (review required): s " + u("8")}},
		{"held and costs money, the swarm merges", u("2") + " " + u("3"), holds, mergeRowsTestCost, true,
			[]string{"  awaiting your merge (costs money) (protected path): s " + u("2"), "  awaiting your merge (costs money): s " + u("3")}},
		{"held, merge = human", u("2") + " " + u("3"), holds, "", false,
			[]string{"  awaiting your merge (protected path): s " + u("2"), "  awaiting your merge: s " + u("3")}},
	}
	for _, c := range cases {
		if got := MergeRows(c.prs, "s", c.holds, c.tag, c.self); !slices.Equal(got, c.want) {
			t.Errorf("%s:\ngot  %q\nwant %q", c.name, got, c.want)
		}
	}
}

// TestDroppedLinesWhat checks the two whats swarm.sh merge records for dropped base lines, and that a
// path or another word is neither.
func TestDroppedLinesWhat(t *testing.T) {
	for what, want := range map[string]bool{
		"dropped base lines: 2, first a.sh: x": true, "dropped base lines unchecked: no base": true,
		"dropped base lines": false, "bin/swarm.sh": false, "unreadable: gh failed": false, "": false,
	} {
		if got := DroppedLinesWhat(what); got != want {
			t.Errorf("DroppedLinesWhat(%q) = %v, want %v", what, got, want)
		}
	}
}

// mergeRowsTestGone is the store with one file gone at its read: a state file a merge's reconcile
// removed after the board was listed.
type mergeRowsTestGone struct {
	store.Files
	gone string
}

// ReadFile reads path, and fails as a file that is not there for gone.
func (s mergeRowsTestGone) ReadFile(path string) ([]byte, error) {
	if path == s.gone {
		return nil, fs.ErrNotExist
	}
	return s.Files.ReadFile(path)
}

// TestProtectedHolds checks protected_holds' rules on a board of three stories: an entry the last heads
// pass read at another head after the hold is stale and left out, one read at its head or before the
// hold stands, a short entry or one with no https:// URL is skipped, urls gives every entry's URL
// stale or not, a state file gone at its read holds nothing, and one it cannot read is an error naming
// it. If a rule drifts, its case goes red.
func TestProtectedHolds(t *testing.T) {
	root := t.TempDir()
	board, state := root+"/docs", root+"/.swarm/board-state/stories/"
	write := func(p, s string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	u := func(n string) string { return mergeRowsTestURL + n }
	for _, s := range []string{"a", "b", "c"} {
		write(board+"/stories/"+s+".md", "---\nstatus: review\n---\n")
	}
	write(board+"/stories/README.md", "")
	write(state+"a", "status: review\nprotected:  "+u("1")+" aaaa 100 bin/x.sh | "+u("2")+" bbbb 100 hooks/y.sh | "+u("3")+" cccc 300 a b\n")
	write(state+"b", "protected: "+u("4")+" dddd 100 | http://x/5 eeee 100 c.sh | "+u("6")+" ffff 100 dropped base lines: 1, first d: e\n")
	write(state+"README", "protected: "+u("9")+" zzzz 1 never.sh\n")
	held := root + "/.swarm/lead/held"
	// PR 1 read at a new head after its hold: stale. PR 2 at its own head, PR 3 before its hold: both stand.
	write(held, u("1")+" new1 200\n"+u("2")+" bbbb 200\n"+u("3")+" new3 200\n")
	d := ProtectedHoldsDeps{Store: store.Files{}, Board: board, ProjectDir: root, Held: held}
	want := u("2") + " hooks/y.sh\n" + u("3") + " a b\n" + u("6") + " dropped base lines: 1, first d: e\n"
	if got, err := ProtectedHolds(d, false); err != nil || got != want {
		t.Errorf("holds: got %q, %v\nwant %q", got, err, want)
	}
	wantURLs := u("1") + "\n" + u("2") + "\n" + u("3") + "\n" + u("6") + "\n"
	if got, err := ProtectedHolds(d, true); err != nil || got != wantURLs {
		t.Errorf("urls: got %q, %v\nwant %q", got, err, wantURLs)
	}
	d.Store = mergeRowsTestGone{gone: state + "a"}
	if got, err := ProtectedHolds(d, false); err != nil || got != u("6")+" dropped base lines: 1, first d: e\n" {
		t.Errorf("a's state file gone at its read: got %q, %v, want b's hold alone", got, err)
	}
	d.Store = store.Files{}
	if err := os.Chmod(state+"b", 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(state+"b", 0o644) })
	if _, err := ProtectedHolds(d, false); err == nil || !strings.Contains(err.Error(), state+"b") || errors.Is(err, fs.ErrNotExist) {
		t.Errorf("b's state file unreadable: got %v, want an error naming it", err)
	}
}
