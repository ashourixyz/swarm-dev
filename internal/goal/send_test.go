package goal

import (
	"errors"
	"testing"
	"time"
)

// sendFake is SendDeps over scripted reads: each State and Entry read takes the next from its list and
// keeps the last once the list runs out, and each Nap moves the clock on a second.
type sendFake struct {
	states, entries []string
	mtime           int64
	hasMtime        bool
	deliverErr      error
	now             time.Time
	delivered       int
	sent            string
	entryReads      int
}

func (f *sendFake) deps() SendDeps {
	return SendDeps{
		State:   func() string { return sendNext(&f.states) },
		Mtime:   func() (int64, bool) { return f.mtime, f.hasMtime },
		Deliver: func(msg string) error { f.delivered++; f.sent = msg; return f.deliverErr },
		Entry:   func() string { f.entryReads++; return sendNext(&f.entries) },
		Nap:     func(float64) error { f.now = f.now.Add(time.Second); return nil },
		Now:     func() time.Time { return f.now },
	}
}

func sendNext(l *[]string) string {
	v := (*l)[0]
	if len(*l) > 1 {
		*l = (*l)[1:]
	}
	return v
}

// sendSince is the since every case passes: an mtime at or after it is the brief's work.
const sendSince = 1000

func sendArgs(kind string) SendArgs {
	return SendArgs{Slug: "gl1", Name: "gl1", Kind: kind, Condition: sendCondition, Since: sendSince, TimeoutMs: 3000}
}

// sendCondition is the goal file's text every case passes, as bash wrote it: the condition and a newline.
const sendCondition = "Every item  holds.\n\tReply when done.\n"

// Send types Message's line for the goal file's condition: one line, its whitespace squeezed.
func TestSendTypesTheMessage(t *testing.T) {
	f := &sendFake{states: []string{"busy"}, entries: []string{"set"}, now: time.Unix(0, 0)}
	if err := Send(f.deps(), sendArgs(KindBrief)); err != nil {
		t.Fatalf("Send: %v", err)
	}
	if want := "/goal Every item holds. Reply when done."; f.sent != want {
		t.Errorf("Send typed %q, want %q", f.sent, want)
	}
}

// The outcomes bash's send_goal recorded, its die lines word for word without "swarm: ".
func TestSend(t *testing.T) {
	cases := []struct {
		name, kind      string
		states, entries []string
		mtime           int64
		hasMtime        bool
		since           float64 // sendSince when 0
		want            string  // "" for nil
		delivered       int
	}{
		{name: "busy", kind: KindBrief, states: []string{"gone", "busy"}, entries: []string{"set"}, delivered: 1},
		{name: "idle with work", kind: KindBrief, states: []string{"idle"}, mtime: sendSince, hasMtime: true,
			entries: []string{"continuing"}, delivered: 1},
		{name: "idle with work just before a sub-second since", kind: KindBrief, states: []string{"idle"}, mtime: sendSince, hasMtime: true, since: sendSince + 0.5, entries: []string{"set"},
			want: "gl1: the brief was delivered, but its session did not read busy, or idle with work since the brief, within 3s (idle), so no /goal was sent; do not send it again"},
		{name: "idle with none", kind: KindBrief, states: []string{"idle"}, mtime: sendSince - 1, hasMtime: true, entries: []string{"set"},
			want: "gl1: the brief was delivered, but its session did not read busy, or idle with work since the brief, within 3s (idle), so no /goal was sent; do not send it again"},
		{name: "findings idle with work", kind: KindFindings, states: []string{"idle"}, mtime: sendSince, hasMtime: true, entries: []string{"set"},
			want: "gl1: the findings were delivered, but its session did not read busy within 3s (idle), so no /goal was sent; do not send them again"},
		{name: "waiting", kind: KindBrief, states: []string{"waiting: a permission"}, entries: []string{"set"},
			want: "gl1: the brief was delivered, but its builder is waiting on a permission, so no /goal was sent; answer it (herdr agent read gl1); do not send it again"},
		{name: "waiting bare", kind: KindFindings, states: []string{"busy", "waiting"}, entries: []string{"set"}, delivered: 1},
		{name: "waiting for nothing said", kind: KindFindings, states: []string{"waiting"}, entries: []string{"set"},
			want: "gl1: the findings were delivered, but its builder is waiting on a prompt, so no /goal was sent; answer it (herdr agent read gl1); do not send them again"},
		{name: "a refusal", kind: KindBrief, states: []string{"busy"}, entries: []string{"", "refused: /goal can't run while hooks are restricted"}, delivered: 1,
			want: "gl1: the brief was delivered, but Claude Code refused its /goal (/goal can't run while hooks are restricted); its builder is still open; do not send it again"},
		{name: "a pasted entry, then set", kind: KindBrief, states: []string{"busy"}, entries: []string{"pasted", "pasted", "set"}, delivered: 1},
		{name: "a pasted entry", kind: KindFindings, states: []string{"busy"}, entries: []string{"", "pasted"}, delivered: 1,
			want: "gl1: the findings were delivered, but its /goal was pasted as text, not run: its session log shows it queued as a prompt and no goal set; its builder is still open; do not send them again"},
		{name: "no entry", kind: KindBrief, states: []string{"busy"}, entries: []string{""}, delivered: 1,
			want: "gl1: the brief was delivered, but its session log shows no goal set for its condition 3s after the /goal; its builder is still open; do not send it again"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := &sendFake{states: tc.states, entries: tc.entries, mtime: tc.mtime, hasMtime: tc.hasMtime, now: time.Unix(0, 0)}
			a := sendArgs(tc.kind)
			if tc.since != 0 {
				a.Since = tc.since
			}
			err := Send(f.deps(), a)
			got := ""
			if err != nil {
				got = err.Error()
			}
			if got != tc.want {
				t.Errorf("Send's error:\n got %q\nwant %q", got, tc.want)
			}
			if f.delivered != tc.delivered {
				t.Errorf("Send delivered the /goal %d times, want %d", f.delivered, tc.delivered)
			}
		})
	}
}

// A pasted entry waits out the deadline: the poll reads it once a second, from the send to the bound.
func TestSendPastedWaitsOutTheDeadline(t *testing.T) {
	f := &sendFake{states: []string{"busy"}, entries: []string{"pasted"}, now: time.Unix(0, 0)}
	if err := Send(f.deps(), sendArgs(KindBrief)); err == nil {
		t.Fatal("Send took a pasted /goal as set")
	}
	if f.entryReads != 4 {
		t.Errorf("the poll read the entry %d times over a 3 s bound, want 4 (at 0, 1, 2 and 3 s)", f.entryReads)
	}
}

// A failed once delivery is send_goal's die, word for word, and nothing is polled.
func TestSendDeliverFails(t *testing.T) {
	f := &sendFake{states: []string{"busy"}, entries: []string{"set"}, deliverErr: errors.New("gl1: herdr could not send it the prompt; see herdr agent read gl1"), now: time.Unix(0, 0)}
	err := Send(f.deps(), sendArgs(KindBrief))
	if err == nil || err.Error() != "gl1: herdr could not send it the prompt; see herdr agent read gl1" {
		t.Errorf("Send's error is %v, want the delivery's", err)
	}
	if f.entryReads != 0 {
		t.Errorf("Send read the goal entry %d times after a failed delivery, want 0", f.entryReads)
	}
}

// A timeout under a second gives one read and a bound of 0s, as bash's integer division did.
func TestSendSubSecondTimeout(t *testing.T) {
	f := &sendFake{states: []string{"gone", "busy"}, entries: []string{"set"}, now: time.Unix(0, 0)}
	a := sendArgs(KindBrief)
	a.TimeoutMs = 999
	err := Send(f.deps(), a)
	want := "gl1: the brief was delivered, but its session did not read busy, or idle with work since the brief, within 0s (gone), so no /goal was sent; do not send it again"
	if err == nil || err.Error() != want {
		t.Errorf("Send's error is %v, want %q", err, want)
	}
}
