package next

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/epicguard"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/graph"
	"github.com/redscaresu/swarm-dev/internal/hld"
	"github.com/redscaresu/swarm-dev/internal/merge"
)

// waitItemURL starts the PR URLs of these tests.
const waitItemURL = "https://github.com/o/r/pull/"

// waitItemDeps is a WaitDeps over a temp board holding files, by their path under it. The merge rows
// are MergeRows' over each item's prs:, and an item named unread gets no entry, nor does one after it.
// An HLD's plan or finish PR is open when prOpen names it.
func waitItemDeps(t *testing.T, files map[string]string, prOpen ...string) WaitDeps {
	t.Helper()
	root := t.TempDir()
	board := filepath.Join(root, "docs")
	for name, text := range files {
		p := filepath.Join(board, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	r := frontmatter.Reader{Store: store.Files{}, Board: board, ProjectDir: root}
	return WaitDeps{
		Graph:      graph.Graph{Reader: r, Repo: git.Repo{}},
		InRepo:     true,
		AgentKinds: "code",
		Draft: epicguard.Draft{Store: r.Store, Board: board,
			Grants: func(_ string, data []byte) ([]string, int, error) { return hld.GrantsData(data) }},
		MergeRows: func(files []string, holds string, _ bool) ([]string, error) {
			var out []string
			for _, f := range files {
				name := readySlug(f)
				if name == "unread" {
					break
				}
				if strings.Contains(f, "/epics/") {
					name = "epic " + name
				}
				prs, _, err := r.FM(f, "prs")
				if err != nil {
					return out, err
				}
				out = append(out, strings.Join(MergeRows(strings.TrimRight(string(prs), "\n"), name, holds, "", false), "\n"))
			}
			return out, nil
		},
		StagedDraft:    func([]string) ([]string, error) { return []string{"staged 0.46.0 0.45.0"}, nil },
		StageWorktrees: func() ([]string, error) { return []string{"0.46.0"}, nil },
		HLDBlocked: func(f string) (string, error) {
			if readySlug(f) == "h-bad" {
				return "its name", nil
			}
			return "", nil
		},
		HLDPROpen:      func(name, kind string) bool { return slices.Contains(prOpen, kind+" "+name) },
		EpicHasStories: func(string) (bool, error) { return false, nil },
		IsEscalated:    func(string) (bool, error) { return false, nil },
	}
}

// TestWaitItems: a board with one item of each kind gives each its parts. If a kind is left unset, a
// staged epic or a draft the lead sets active is marked a decision, a board PR loses its branch, or an
// item names another's file or PR, its item goes red. The rows are WaitingOnUser's, in its order.
func TestWaitItems(t *testing.T) {
	const agreed = "status: agreed"
	d := waitItemDeps(t, map[string]string{
		"stories/blk.md":    frontItem("status: blocked", "depends_on: [lead]"),
		"stories/built.md":  frontItem("status: ready", "kind: code"),
		"stories/kept.md":   frontItem("status: review", "kept: yes", "prs: "+waitItemURL+"1 "+waitItemURL+"2"),
		"stories/later.md":  frontItem("status: later"),
		"stories/lead.md":   frontItem("status: ready", "kind: lead"),
		"stories/merge.md":  frontItem("status: review", "prs: "+waitItemURL+"3"),
		"epics/act.md":      frontItem("status: active"),
		"epics/draft.md":    frontItem("status: draft"),
		"epics/leads.md":    frontItem("status: draft", "parent: act"),
		"epics/parked.md":   frontItem("status: later", "depends_on: [lead]"),
		"epics/reviewed.md": frontItem("status: review", "prs: "+waitItemURL+"4"),
		"epics/staged.md":   frontItem("status: draft", "stage: v0.46.0"),
		"epics/unread.md":   frontItem("status: review", "prs: "+waitItemURL+"5"),
		"hld/h-bad.md":      frontItem(agreed) + "\n## Epics\n",
		"hld/h-draft.md":    frontItem("status: draft"),
		"hld/h-finish.md":   frontItem(agreed, "planned: 2026-12-01") + "\n## Epics\n",
		"hld/h-plan.md":     frontItem(agreed) + "\n## Epics\n",
	}, "plan h-plan", "finish h-finish")
	want := []WaitItem{
		{Kind: WaitBlocked, Slug: "blk", File: "stories/blk.md", Why: "by lead, which no agent builds"},
		{Kind: WaitKept, Slug: "kept", File: "stories/kept.md", URLs: []string{waitItemURL + "1", waitItemURL + "2"}, Why: "not reviewed"},
		{Kind: WaitLaterStory, Slug: "later", File: "stories/later.md"},
		{Kind: WaitReady, Slug: "lead", File: "stories/lead.md", Why: "lead", HoldsUp: []string{"blk", "parked"}, Decision: true},
		{Kind: WaitMerge, Slug: "merge", File: "stories/merge.md", URLs: []string{waitItemURL + "3"}},
		{Kind: WaitDraftEpic, Slug: "draft", File: "epics/draft.md", Decision: true},
		{Kind: WaitDraftEpic, Slug: "leads", File: "epics/leads.md", Why: "parent act is active"},
		{Kind: WaitLaterEpic, Slug: "parked", File: "epics/parked.md", Why: "set it active with agreed: <today> to start it", Decision: true},
		{Kind: WaitMerge, Slug: "reviewed", File: "epics/reviewed.md", URLs: []string{waitItemURL + "4"}},
		{Kind: WaitStagedEpic, Slug: "staged", File: "epics/staged.md", Why: "stage v0.46.0, after v0.45.0"},
		{Kind: WaitMergeUnread, Slug: "unread", File: "epics/unread.md", Why: "its merge rows could not be read"},
		{Kind: WaitStagePR, Slug: "v0.46.0", Branch: "board/stage-v0-46-0"},
		{Kind: WaitUnplannedHLD, Slug: "h-bad", File: "hld/h-bad.md", Why: "its name", Decision: true},
		{Kind: WaitDraftHLD, Slug: "h-draft", File: "hld/h-draft.md", Decision: true},
		{Kind: WaitFinishPR, Slug: "h-finish", File: "hld/h-finish.md", Branch: "board/finish-h-finish"},
		{Kind: WaitPlanPR, Slug: "h-plan", File: "hld/h-plan.md", Branch: "board/plan-h-plan"},
	}
	got, err := d.WaitItems("", false)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := d.WaitingOnUser("", false)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != len(want) || len(rows) != len(want) {
		t.Fatalf("%d items and %d rows, want %d: %q", len(got), len(rows), len(want), rows)
	}
	for i, it := range got {
		if it.Row != rows[i] || !strings.Contains(it.Row, want[i].Slug) {
			t.Errorf("item %d has the row %q, want %q, which names %s", i, it.Row, rows[i], want[i].Slug)
		}
		it.Row, it.File = "", strings.TrimPrefix(it.File, d.Graph.Reader.Board+"/")
		if !reflect.DeepEqual(it, want[i]) {
			t.Errorf("item %d\ngot  %+v\nwant %+v", i, it, want[i])
		}
	}
}

// TestWaitItemsPRs: a story with a protected-path PR, one that needs an approval and a plain one gives
// three items, each with its own PR and tag. If each item is given all the story's PRs, or a tag is
// lost, this goes red.
func TestWaitItemsPRs(t *testing.T) {
	d := waitItemDeps(t, map[string]string{
		"stories/s.md": frontItem("status: review", "prs: "+waitItemURL+"1 "+waitItemURL+"2 "+waitItemURL+"3"),
		"stories/t.md": frontItem("status: blocked", "depends_on: [s]"),
	})
	d.StageWorktrees = func() ([]string, error) { return nil, nil }
	items, err := d.WaitItems(waitItemURL+"1 bin/x.sh\n"+waitItemURL+"2 "+merge.DirectReviewWhat, true)
	if err != nil {
		t.Fatal(err)
	}
	var got [][]string
	for _, it := range items {
		if it.Kind == WaitMerge {
			got = append(got, append([]string{it.Slug, it.Why, strings.Join(it.HoldsUp, " ")}, it.URLs...))
		}
	}
	want := [][]string{
		{"s", "protected path", "t", waitItemURL + "1"},
		{"s", "review required", "t", waitItemURL + "2"},
		{"s", "", "t", waitItemURL + "3"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("the story's PR items\ngot  %q\nwant %q", got, want)
	}
}

// TestWaitMergeItemTags: a merge row's tags are its item's Why, every one of them. If the second of two
// tags is lost or keeps its brackets, this goes red.
func TestWaitMergeItemTags(t *testing.T) {
	row := MergeRows(waitItemURL+"1", "epic e", waitItemURL+"1 bin/x.sh", " (costs money)", true)[0]
	if got, want := waitMergeItem("/b/epics/e.md", row).Why, "costs money, protected path"; got != want {
		t.Errorf("Why of %q = %q, want %q", row, got, want)
	}
}

// TestWaitItemsRefused: a stop note with the needs-user: line gives its story one item with every PR, the
// reason and the note's time, in place of the story's merge rows or its kept one. If a note with no such line,
// or one of a story that is done, has no PR or has left the board gave an item, the story after it lost its own
// merge row, an epic's row named a refused PR again, or WaitingOnUser dropped a merge row the lead's queue reads, this goes red.
func TestWaitItemsRefused(t *testing.T) {
	const line = "needs-user: merge refused by Claude Code: "
	review := func(n string, more ...string) string {
		return frontItem(append([]string{"status: review", "prs: " + waitItemURL + n}, more...)...)
	}
	d := waitItemDeps(t, map[string]string{
		"stories/a-two.md":    review("1 " + waitItemURL + "2"),
		"stories/b-plain.md":  review("3"),
		"stories/c-done.md":   frontItem("status: done", "prs: "+waitItemURL+"4"),
		"stories/d-no-pr.md":  frontItem("status: review"),
		"stories/e-kept.md":   review("5", "kept: 2027-01-01"),
		"stories/f-silent.md": review("6"),
		"stories/g-last.md":   review("7"),
		"stories/h-waits.md":  frontItem("status: blocked", "depends_on: [a-two]"),
		"epics/both.md":       review("1 " + waitItemURL + "8"),
		"epics/commas.md":     frontItem("status: review", "prs: "+waitItemURL+"8,"+waitItemURL+"1,"+waitItemURL+"9"),
		"epics/list.md":       frontItem("status: review", `prs: ["`+waitItemURL+`1", "`+waitItemURL+`8"]`),
		"epics/same.md":       review("2"),
	})
	d.StageWorktrees = func() ([]string, error) { return nil, nil }
	at := time.Date(2027, 1, 1, 9, 0, 0, 0, time.UTC)
	for slug, more := range map[string]string{
		"a-two": line + "\x1b[31mUndermining Oversight\r\n", "b-plain": "the user decides\n", "c-done": line + "x\n",
		"d-no-pr": line + "x\n", "e-kept": line + "y", "f-silent": line + "\n", "gone": line + "x\n",
	} {
		note := d.Graph.Reader.ProjectDir + "/.swarm/reviews/" + slug + ".stop.md"
		if err := os.MkdirAll(filepath.Dir(note), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(note, []byte("review-"+slug+" stopped on abc: denied\n"+more), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(note, at, at); err != nil {
			t.Fatal(err)
		}
	}
	items, err := d.WaitItems("", false)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, it := range items {
		if it.Kind == WaitBlocked {
			continue
		}
		if refused := it.Kind == WaitRefused; refused != it.Since.Equal(at) || refused == it.Since.IsZero() {
			t.Errorf("%s, a %s, waits since %v, want the note's time for a refused merge alone", it.Slug, it.Kind, it.Since)
		}
		got = append(got, it.Row)
	}
	said := func(slug, prs, why string) string {
		return "  refused merge: " + slug + " " + prs + ", Claude Code refused the swarm's merge, so it waits for your yes (" + why + ")"
	}
	want := []string{
		said("a-two", waitItemURL+"1 "+waitItemURL+"2", "[31mUndermining Oversight"),
		"  awaiting your merge: b-plain " + waitItemURL + "3",
		"  awaiting your merge: d-no-pr ",
		said("e-kept", waitItemURL+"5", "y"),
		said("f-silent", waitItemURL+"6", "it gave no reason"),
		"  awaiting your merge: g-last " + waitItemURL + "7",
		"  awaiting your merge: epic both " + waitItemURL + "8",
		"  awaiting your merge: epic commas " + waitItemURL + "8 " + waitItemURL + "9",
		"  awaiting your merge: epic list " + waitItemURL + "8",
	}
	if !slices.Equal(got, want) {
		t.Errorf("the rows are\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if it := items[0]; it.Why != "[31mUndermining Oversight" || !slices.Equal(it.URLs, []string{waitItemURL + "1", waitItemURL + "2"}) || !slices.Equal(it.HoldsUp, []string{"h-waits"}) {
		t.Errorf("the first item is %+v, want the reason, both PRs and h-waits held up", it)
	}
	rows, err := d.WaitingOnUser("", false)
	if all := strings.Join(rows, "\n"); err != nil || strings.Contains(all, "refused merge") || !strings.Contains(all, "awaiting your merge: a-two ") {
		t.Errorf("WaitingOnUser gives\n%s\n%v; want a-two's merge row and no refused one", all, err)
	}
}
