package notify

import (
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/next"
)

// leadTestItem is the lead's item of this kind, since the clock's start less 20 minutes.
func leadTestItem(kind next.WaitKind) Item {
	return Item{Kind: kind, Slug: "sess-a", Link: "101", Since: notifyAt.Add(-20 * time.Minute)}
}

// leadTestPRs is n PRs to merge.
func leadTestPRs(n int) []Item {
	var out []Item
	for i := range n {
		out = append(out, notifyPR(i+1))
	}
	return out
}

// leadTestSend runs Send and wants its result to be want.
func leadTestSend(t *testing.T, r *notifyRig, items []Item, want Posted) {
	t.Helper()
	d, _ := r.sender()
	got, err := Send(d, items, r.read())
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != len(want) {
		t.Errorf("Send posted %v, want %v", got, want)
	}
	for k, n := range want {
		if got[k] != n {
			t.Errorf("Send posted %v, want %v", got, want)
		}
	}
}

// If a sender that did not look at the lead dropped its row, one stop would notify again and again; if one
// that saw the lead back kept it, the file would fill with old stops: this goes red.
func TestLeadRowsLeaveWithTheLeadBack(t *testing.T) {
	for _, kind := range []next.WaitKind{LeadGone, LeadQuiet} {
		r := newNotifyRig(t)
		d, _ := r.sender()
		r.send(d, 1, leadTestItem(kind))
		r.at(time.Minute)
		if _, err := Send(d, nil, Read{Kinds: []next.WaitKind{next.WaitMerge}, At: r.now}); err != nil {
			t.Fatal(err)
		}
		if got := r.record(); !strings.Contains(got, "sess-a") {
			t.Errorf("%s: a Send that did not read the kind left %q, want its row kept", kind, got)
		}
		if _, err := Send(d, nil, Read{Kinds: []next.WaitKind{LeadGone, LeadQuiet}, At: r.now}); err != nil {
			t.Fatal(err)
		}
		if got := r.record(); strings.Contains(got, "sess-a") {
			t.Errorf("%s: a Send that read the kind, with the lead back, left %q, want no row", kind, got)
		}
	}
}

// If the lead's stop waited for a group, came second in the text or went uncounted, the user would miss what
// holds up the rest: this goes red.
func TestLeadQuietBesidePRs(t *testing.T) {
	r := newNotifyRig(t)
	items := append(leadTestPRs(12), leadTestItem(LeadQuiet))
	leadTestSend(t, r, items, Posted{LeadQuiet: 1, next.WaitMerge: 12})
	r.wantPosts(1)
	want := "shop: the lead has been quiet for 20 min: in its session, run swarm.sh wait --lead. 12 waiting on you, 12 new: 12 merge. See swarm.sh waits"
	if r.posts[0] != want {
		t.Errorf("the post is %q, want %q", r.posts[0], want)
	}
	leadTestSend(t, r, items, nil)
	r.wantPosts(1)
}

// If only the new items were counted, a user who missed the earlier notification would read that nothing
// waits; if a PR that is not ready was, they would look for work that is not there: this goes red.
func TestLeadGoneCountsWhatWasSent(t *testing.T) {
	r := newNotifyRig(t)
	prs := leadTestPRs(12)
	leadTestSend(t, r, prs, Posted{next.WaitMerge: 12})
	r.at(time.Minute)
	d, _ := r.sender()
	d.Check = func(items []Item) []Item {
		var out []Item
		for _, it := range items {
			if it.Slug != "story-13" {
				out = append(out, it)
			}
		}
		return out
	}
	items := append(leadTestPRs(13), Item{Kind: next.WaitBlocked, Slug: "story-b"}, leadTestItem(LeadGone))
	r.send(d, 2, items...)
	want := "shop: the lead's session has ended: open it again and run /swarm-dev:swarm. 12 waiting on you. See swarm.sh waits"
	if r.posts[1] != want {
		t.Errorf("the post is %q, want %q", r.posts[1], want)
	}
}

// If a sender with the lead's item alone gave a count, it would say that 0 wait, which it does not know:
// this goes red.
func TestLeadAloneGivesNoCount(t *testing.T) {
	got := postText("shop", []Item{leadTestItem(LeadGone)}, 0, notifyAt)
	if want := "shop: the lead's session has ended: open it again and run /swarm-dev:swarm"; got != want {
		t.Errorf("postText = %q, want %q", got, want)
	}
}

// If the key left out since when, the lead's second stop in one process would be silent: this goes red.
func TestLeadEachStopIsAWait(t *testing.T) {
	r := newNotifyRig(t)
	d, _ := r.sender()
	stop := leadTestItem(LeadQuiet)
	r.send(d, 1, stop)
	stop.Since = notifyAt
	r.at(15 * time.Minute)
	r.send(d, 2, stop)
}

// If MoveRow left the old lead's row, or took the lock with nothing to change, rows would pile up and each run
// beside a working lead would write: this goes red.
func TestLeadMoveRow(t *testing.T) {
	r := newNotifyRig(t)
	d, st := r.sender()
	writes := 0
	st.onWrite = func() error { writes++; return nil }
	move := func(name string, want int) {
		t.Helper()
		if err := d.MoveRow(RowLeadGone, name); err != nil {
			t.Fatal(err)
		}
		if writes != want {
			t.Errorf("after MoveRow to %q: %d writes in all, want %d", name, writes, want)
		}
	}
	move("", 0)
	if err := d.SetRow(RowYes); err != nil {
		t.Fatal(err)
	}
	move(RowLeadGone+"sess-a:101", 2)
	move(RowLeadGone+"sess-b:202", 3)
	for name, want := range map[string]bool{RowLeadGone + "sess-a:101": false, RowLeadGone + "sess-b:202": true, RowYes: true} {
		if at, err := d.Row(name); err != nil || at.IsZero() == want {
			t.Errorf("Row(%q) = %v, %v; want it there: %v", name, at, err, want)
		}
	}
	move("", 4)
	move("", 4)
	if at, err := d.Row(RowYes); err != nil || at.IsZero() {
		t.Errorf("Row(%q) = %v, %v; want it kept", RowYes, at, err)
	}
}
