package touchesrows

import (
	"slices"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// unreadTestHeader is swarm.sh tell's header on a note written minutes before idleTestNow.
func unreadTestHeader(minutes float64) string {
	return "From the lead (" + time.Unix(int64(idleTestNow-minutes*60), 0).UTC().Format(idleTestTimeForm) + "):\n\nstart r\n\n"
}

// If next's ready line keeps offering a note to a conductor whose inbox has held one for over an
// hour, the first case goes red; if it offers the restart inside the hour, or for a read in progress
// (<name>.reading.md), the others do.
func TestUnreadRestartsInPlaceOfANote(t *testing.T) {
	c := idleTestCase{
		Stories: []idleTestFile{{Slug: "r", Front: []string{"status: ready", "kind: code", "epic: e", "touches: [r.go]"}}},
		Epics:   []idleTestFile{{Slug: "e", Front: []string{"status: active"}}},
		Events:  [][]any{{-120.0, "conduct", "e", "lead", "ok"}},
	}
	tell := "idle: r is ready with no build, exit: swarm.sh tell conduct-e note <file>"
	for name, tc := range map[string]struct {
		file, text string
		want       string
	}{
		"61 minutes old":     {"conduct-e.md", unreadTestHeader(61), "idle: r is ready with no build, exit: swarm.sh close conduct-e, then swarm.sh conduct e"},
		"59 minutes old":     {"conduct-e.md", unreadTestHeader(59), tell},
		"a read in progress": {"conduct-e.reading.md", unreadTestHeader(61), tell},
	} {
		root := idleTestBuild(t, c, idleTestNow)
		b := idleTestBoard(root)
		idleTestWrite(t, b.Project+"/.swarm/inbox/"+tc.file, tc.text)
		got, err := Idle(store.Files{}, idleTestStandIn(t, c, root), b, c.args(idleTestNow))
		if err != nil || !slices.Equal(got, []string{tc.want}) {
			t.Errorf("%s: got %q, %v; want %q", name, got, err, tc.want)
		}
	}
}

// If UnreadSince ages an inbox by its mtime while a header gives the first note's time, a conductor
// sent a note every half hour is never flagged; if it drops the mtime for an inbox with no header, one
// is never flagged either. If UnreadRestart stops starting the backlog with --backlog, this goes red.
func TestUnreadSince(t *testing.T) {
	text := "From the lead (2026-12-14T10:00:00Z):\n\none\n\nFrom the lead (2026-12-14T10:50:00Z):\n\ntwo\n\n"
	want := float64(time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC).Unix())
	if got := UnreadSince(text, want+3000); got != want {
		t.Errorf("UnreadSince with headers = %v, want %v, the first note's", got, want)
	}
	for _, sender := range []string{"conduct-f", "review-s"} {
		if got := UnreadSince("From "+sender+" (2026-12-14T09:50:00Z):\n\none\n\n"+text, want+3000); got != want-600 {
			t.Errorf("UnreadSince with a first note from %s = %v, want %v, its time", sender, got, want-600)
		}
	}
	if got := UnreadSince("a note with no header\n", 42); got != 42 {
		t.Errorf("UnreadSince with no header = %v, want the mtime 42", got)
	}
	if UnreadOver(0, UnreadNoteMinutes*60) || !UnreadOver(0, UnreadNoteMinutes*60+1) {
		t.Error("UnreadOver: want a note unread only once it is older than UnreadNoteMinutes")
	}
	if got := UnreadRestart("conduct-backlog-p-abc123", ""); got != "swarm.sh close conduct-backlog-p-abc123, then swarm.sh conduct --backlog" {
		t.Errorf("UnreadRestart for the backlog: %q", got)
	}
}
