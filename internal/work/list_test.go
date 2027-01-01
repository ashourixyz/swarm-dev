package work

import (
	"errors"
	"maps"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/stalls"
)

var listTestNow = time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)

// listTestEvent is one events.tsv row.
func listTestEvent(command, slug, outcome string) string {
	return "2027-01-01T10:00:00Z\t" + command + "\t" + slug + "\tw:1\t" + outcome + "\n"
}

// Every item but a done one is listed, and a story and an epic that share a slug both are. If a later, draft
// or split item were left out, this goes red.
func TestListItems(t *testing.T) {
	w := ownerTestNew()
	w.b.Stories, w.b.Epics = map[string]stalls.Story{}, map[string]string{}
	for _, s := range []string{"ready", "blocked", "review", "later", "draft", "done"} {
		w.b.Stories[s] = stalls.Story{FM: ownerTestFM("status=" + s)}
	}
	for _, e := range []string{"active", "draft", "split", "later", "done"} {
		w.b.Epics[e] = e
	}
	want := []OwnerItem{{Slug: "blocked"}, {Slug: "draft"}, {Slug: "later"}, {Slug: "ready"}, {Slug: "review"},
		{Epic: true, Slug: "active"}, {Epic: true, Slug: "draft"}, {Epic: true, Slug: "later"}, {Epic: true, Slug: "split"}}
	if got := ListItems(w.b); !slices.Equal(got, want) {
		t.Errorf("ListItems = %v\nwant %v", got, want)
	}
}

// Each sign that a story may have a PR makes it be looked for, so its owner is not known while GitHub does not
// answer. If one sign were dropped, such a story would read as one with no build.
func TestListHasPR(t *testing.T) {
	for name, set := range map[string]func(*ownerTestWorld){
		"prs":       func(w *ownerTestWorld) { w.b.Stories["s"].FM["prs"] = ownerTestURL },
		"in review": func(w *ownerTestWorld) { w.b.Stories["s"].FM["status"] = "review" },
		"briefed":   func(w *ownerTestWorld) { w.set("s", func(s *stalls.Story) { s.Briefed = true }) },
		"started":   func(w *ownerTestWorld) { w.set("s", func(s *stalls.Story) { s.Worktree = true }) },
	} {
		w := ownerTestNew()
		set(w)
		if !ListHasPR(w.b, "s", false) {
			t.Errorf("%s: no PR is looked for", name)
		}
	}
	w := ownerTestNew()
	if ListHasPR(w.b, "s", false) || !ListHasPR(w.b, "s", true) {
		t.Error("a ready story with no sign of a build has a PR by its own branch's commit alone")
	}
}

// A story's owner turns on its red PR before a pending one, that before any other open one, and on a merged
// one last. If the order changed, or a closed PR were taken, a story with two PRs would have the wrong owner.
func TestListPRs(t *testing.T) {
	pr := func(url string, change func(*PRsFacts)) PRsFacts {
		f := PRsFacts{URL: url, Slugs: []string{"s"}, State: PRsOpen, Checks: 1, Opened: listTestNow.Add(-time.Hour)}
		change(&f)
		return f
	}
	worst := []PRsFacts{
		pr("red", func(f *PRsFacts) { f.Red = []string{"test"} }),
		pr("pending", func(f *PRsFacts) { f.Pending = []string{"test"} }),
		pr("green", func(f *PRsFacts) { f.Queued = true }),
		pr("merged", func(f *PRsFacts) { f.State, f.Checks = PRsMerged, 0 }),
		pr("closed", func(f *PRsFacts) { f.State = PRsClosed }),
	}
	want := []OwnerPR{{URL: "red", Red: true}, {URL: "pending", Pending: true}, {URL: "green", Queued: true}, {URL: "merged", Merged: true}, {}}
	for i := range worst {
		facts := slices.Clone(worst[i:])
		if got := ListPRs(facts, listTestNow)["s"].PR; got != want[i] {
			t.Errorf("of %d PRs the owner turns on %+v; want %+v", len(facts), got, want[i])
		}
		slices.Reverse(facts)
		if got := ListPRs(facts, listTestNow)["s"].PR; got != want[i] {
			t.Errorf("of %d PRs, in reverse, the owner turns on %+v; want %+v", len(facts), got, want[i])
		}
	}
	if got := ListPRs([]PRsFacts{pr("new", func(f *PRsFacts) { f.Checks = 0 })}, listTestNow)["s"]; !got.PR.Pending || got.Unread != "" {
		t.Errorf("a head with no check yet is %+v; want it pending", got)
	}
	got := ListPRs([]PRsFacts{
		pr("half", func(f *PRsFacts) { f.MoreChecks, f.MoreReviews, f.Slugs = true, true, []string{"s", "both"} }),
		pr("bad", func(f *PRsFacts) { f.Err = errors.New("no such PR") }),
	}, listTestNow)
	if s := got["s"]; !strings.HasPrefix(s.Unread, "half: only some of its checks") || len(s.Moved.Unread) != 3 || !s.Moved.At.Equal(listTestNow.Add(-time.Hour)) {
		t.Errorf("a PR not read and one read in part give %+v; want the first reason, all three in its movement, and the time", s)
	}
	if b := got["both"]; !strings.HasPrefix(b.Unread, "half: only some of its checks") || len(b.Moved.Unread) != 2 || b.PR.URL != "half" {
		t.Errorf("the other story of a combined PR has %+v; want that PR alone, its owner not known as a check may be red", b)
	}
	red := pr("red", func(f *PRsFacts) { f.MoreChecks, f.Red = true, []string{"test"} })
	if got := ListPRs([]PRsFacts{red}, listTestNow)["s"]; got.Unread != "" || !got.PR.Red || len(got.Moved.Unread) != 1 {
		t.Errorf("a red PR with more checks than were read is %+v; want it red, as no other check changes that", got)
	}
}

// A conductor's hold lasts until the story's build starts, the newest one counts, and the lead's wins while it
// holds. If a failed hold counted, or an old one outlived its build, a row would name a hold that is over.
func TestListHolds(t *testing.T) {
	got := ListHolds([]byte(listTestEvent("hold", "a", "ok (first)") + listTestEvent("hold", "a", "ok (next wave (2))") +
		listTestEvent("hold", "b", "ok (shared)") + listTestEvent("story", "b", "ok") +
		listTestEvent("hold", "c", "ok (shared)") + listTestEvent("story", "c", "failed") +
		listTestEvent("hold", "d", "failed") + "hold\tshort\n" + listTestEvent("tell", "e", "ok (x)")))
	if want := map[string]string{"a": "next wave (2)", "c": "shared"}; !maps.Equal(got, want) {
		t.Errorf("ListHolds = %v; want %v", got, want)
	}
}

// A read the owner turns on that failed leaves the owner not known, with why.
func TestListOwner(t *testing.T) {
	w := ownerTestNew()
	it := OwnerItem{Slug: "s"}
	if got, want := ListOwner(w.b, it, w.f, "gh failed"), (Owner{Role: OwnerNotKnown, Why: "gh failed"}); got != want {
		t.Errorf("with its PR unread the owner is %+v; want %+v", got, want)
	}
	if got, want := ListOwner(w.b, it, w.f, ""), OwnerOf(w.b, it, w.f); got != want {
		t.Errorf("with every read made the owner is %+v; want %+v", got, want)
	}
}

// The longest quiet comes first, one that never moved before them all, and ties keep their order.
func TestListSort(t *testing.T) {
	row := func(slug string, ago time.Duration) ListRow {
		return ListRow{Item: OwnerItem{Slug: slug}, Moved: Movement{At: listTestNow.Add(-ago)}}
	}
	rows := []ListRow{row("new", time.Hour), row("old", 9*time.Hour), {Item: OwnerItem{Slug: "never"}}, row("old2", 9*time.Hour)}
	ListSort(rows)
	got := ""
	for _, r := range rows {
		got += r.Item.Slug + " "
	}
	if got != "never old old2 new " {
		t.Errorf("the order is %q", got)
	}
}

// A row says each part of it in words: one not known says so, each reason comes once, and a tool's error of
// two lines stays on the row's one line.
func TestListLine(t *testing.T) {
	at := Movement{Event: MovedCommit, At: listTestNow}
	owner := Owner{Role: OwnerBuilder, Wait: OwnerWait{OwnerWaitBuilder, "x"}}
	s, e := OwnerItem{Slug: "x"}, OwnerItem{Epic: true, Slug: "x"}
	for _, c := range []struct {
		row  ListRow
		want string
	}{
		{ListRow{Item: s, Owner: owner, Moved: at}, "story x: owner builder, waits on builder: x; last moved 3 h ago (2027-01-01T12:00:00Z, commit on its branch)"},
		{ListRow{Item: e, Owner: Owner{Role: OwnerLead, Wait: OwnerWait{Kind: OwnerWaitPlan}}, Moved: at},
			"epic x: owner lead, waits on its stories; last moved 3 h ago (2027-01-01T12:00:00Z, commit on its branch)"},
		{ListRow{Item: s, Owner: owner}, "story x: owner builder, waits on builder: x; last moved not known: no counted event was found"},
		{ListRow{Item: s, Owner: Owner{Role: OwnerNotKnown, Why: "a"}, Moved: Movement{Unread: []string{"a", "b\nc"}}, Unread: []string{"d"}},
			"story x: owner not known, waits on not known; last moved not known; not read: a; b c; d"},
		{ListRow{Item: s, Owner: owner, Moved: Movement{Event: MovedMerge, At: listTestNow, Unread: []string{"b"}}},
			"story x: owner builder, waits on builder: x; last moved 3 h ago or less (2027-01-01T12:00:00Z, merge); not read: b"},
	} {
		if got := c.row.Line("3 h"); got != c.want {
			t.Errorf("Line = %s\nwant   %s", got, c.want)
		}
	}
}

// docs/reference-lead.md's entry for swarm.sh work has a line for each event that counts and for each owner.
// If one were added here, or left out there, this goes red.
func TestListDocs(t *testing.T) {
	doc, err := os.ReadFile("../../docs/reference-lead.md")
	if err != nil {
		t.Fatal(err)
	}
	_, entry, ok := strings.Cut(string(doc), "\n**`swarm.sh work`**\n")
	if !ok {
		t.Fatal("docs/reference-lead.md has no entry for swarm.sh work")
	}
	entry, _, _ = strings.Cut(entry, "\n**`")
	for _, e := range MovedEvents {
		if !strings.Contains(entry, "\n- `"+e+"`: ") {
			t.Errorf("the entry has no line for the event %q", e)
		}
	}
	for _, o := range ListOwners {
		if !strings.Contains(entry, "\n| `"+string(o)+"` | ") {
			t.Errorf("the entry has no row for the owner %q", o)
		}
	}
}
