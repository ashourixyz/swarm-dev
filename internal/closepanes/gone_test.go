package closepanes

import "testing"

// goneTestPane is the pane each case closes.
const goneTestPane = "w:p40"

// goneTestReply is herdr's whole answer, on stderr, to a close of a pane it does not have.
const goneTestReply = `{"error":{"code":"pane_not_found","message":"pane w:p40 not found"},"id":"cli:pane:close"}`

// If PaneGone read a failed close as closed, missed either of herdr's not-found forms, took another
// pane's not-found or a longer word for this pane's, or read a pane herdr still lists as gone, a row
// goes red.
func TestPaneGone(t *testing.T) {
	for _, tc := range []struct {
		name string
		r    Reply
		want Shut
	}{
		{"an empty reply after a close", Reply{}, Closed},
		{"a close that printed something and succeeded", Reply{Out: "ok\n"}, Closed},
		{"herdr's whole not-found answer on stderr", Reply{Err: goneTestReply + "\n", Failed: true}, Gone},
		{"pane_not_found alone", Reply{Err: "pane_not_found", Failed: true}, Gone},
		{"pane <id> not found alone", Reply{Err: "error: pane w:p40 not found\n", Failed: true}, Gone},
		{"pane_not_found on stdout", Reply{Out: "warning\npane_not_found\n", Failed: true}, Gone},
		{"another pane not found", Reply{Err: "pane w:p41 not found\n", Failed: true}, Open},
		{"a longer word holding the code", Reply{Err: "xpane_not_found_y\n", Failed: true}, Open},
		{"the two words split over two lines", Reply{Err: "pane w:p40\nnot found\n", Failed: true}, Open},
		{"a pane herdr still lists, its close failing with nothing said", Reply{Failed: true}, Open},
		{"a pane herdr still lists, its close failing with another error", Reply{
			Err: `{"error":{"code":"server_unavailable","message":"herdr is busy"}}`, Failed: true}, Open},
	} {
		if got := PaneGone(goneTestPane, tc.r); got != tc.want {
			t.Errorf("%s: PaneGone gave %q, want %q", tc.name, got, tc.want)
		}
	}
}

// A pane id holding regexp characters is matched as text: if the id went into the pattern unquoted,
// w.p40 would match a reply about w:p40.
func TestPaneGoneQuotesThePane(t *testing.T) {
	if got := PaneGone("w.p40", Reply{Err: "pane w:p40 not found", Failed: true}); got != Open {
		t.Errorf("PaneGone(w.p40) of another pane's not-found gave %q, want %q", got, Open)
	}
	if got := PaneGone("w.p40", Reply{Err: "pane w.p40 not found", Failed: true}); got != Gone {
		t.Errorf("PaneGone(w.p40) of its own not-found gave %q, want %q", got, Gone)
	}
}
