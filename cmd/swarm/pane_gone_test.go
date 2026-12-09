package main

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// paneGoneHerdr answers PaneClose with out, errOut and err, and records each pane and bound it got.
type paneGoneHerdr struct {
	out, errOut string
	err         error
	panes       []string
	bounds      []time.Duration
}

func (h *paneGoneHerdr) PaneClose(pane string, bound time.Duration) (string, string, error) {
	h.panes, h.bounds = append(h.panes, pane), append(h.bounds, bound)
	return h.out, h.errOut, h.err
}

// paneGoneRun runs the entry with args over h and gives its exit code, stdout and stderr.
func paneGoneRun(h *paneGoneHerdr, args ...string) (int, string, string) {
	var out, errs strings.Builder
	c := &call{args: args, stdin: strings.NewReader(""), stdout: &out, stderr: &errs, store: store.Files{}}
	return paneGoneCmd(c, h), out.String(), errs.String()
}

// If the entry exited 1 on a gone pane, 0 on one still open, printed herdr's reply, closed another
// pane or ran herdr unbounded, a row goes red: close_pane reads the exit code and the word.
func TestPaneGoneExitsOnTheAnswer(t *testing.T) {
	failed := errors.New("exit status 1")
	for _, tc := range []struct {
		name, errOut string
		err          error
		code         int
		out          string
	}{
		{"a pane herdr closed", "", nil, 0, "closed\n"},
		{"a pane herdr no longer has", `{"error":{"code":"pane_not_found","message":"pane w:p40 not found"}}`, failed, 0, "gone\n"},
		{"a pane herdr could not close", "", failed, paneGoneOpen, "open\n"},
	} {
		h := &paneGoneHerdr{errOut: tc.errOut, err: tc.err}
		code, out, errs := paneGoneRun(h, "w:p40")
		if code != tc.code || out != tc.out || errs != "" || strings.Join(h.panes, " ") != "w:p40" ||
			len(h.bounds) != 1 || h.bounds[0] != paneGoneBound {
			t.Errorf("%s: code %d, stdout %q, stderr %q, closes %v within %v; want %d, %q, nothing, one close of w:p40 within %v",
				tc.name, code, out, errs, h.panes, h.bounds, tc.code, tc.out, paneGoneBound)
		}
	}
}

// With a wrong number of arguments the entry stops in one line with exitUsage, closing nothing.
func TestPaneGoneArgumentCount(t *testing.T) {
	for _, args := range [][]string{nil, {"w:p40", "w:p41"}} {
		h := &paneGoneHerdr{}
		code, out, errs := paneGoneRun(h, args...)
		if code != exitUsage || out != "" || !strings.Contains(errs, "_pane-gone takes <pane>") || len(h.panes) != 0 {
			t.Errorf("args %q: code %d, stdout %q, stderr %q, closes %v; want %d, nothing, the usage line, none",
				args, code, out, errs, h.panes, exitUsage)
		}
	}
}
