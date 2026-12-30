package main

import (
	"bytes"
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/reconcile"
)

// combinedIntoTestHost answers each gh call, by its arguments, and keeps the calls. One it has no answer for fails.
type combinedIntoTestHost struct {
	answers map[string]string
	calls   []string
}

func (h *combinedIntoTestHost) Run(_ context.Context, args ...string) iface.GhResult {
	call := strings.Join(args, " ")
	h.calls = append(h.calls, call)
	if out, ok := h.answers[call]; ok {
		return iface.GhResult{Stdout: []byte(out)}
	}
	return iface.GhResult{Exit: 1}
}

// If the comments were read on one page alone, a marker past it would be missed and the story reopened; if either
// read followed GH_HOST, it would ask another server; if they were read with no closer, whose comment counts for
// none, each such PR would cost a read: this goes red.
func TestCombinedInto(t *testing.T) {
	const (
		issue    = "api repos/o/r/issues/7 --hostname github.com"
		comments = "api --paginate repos/o/r/issues/7/comments?per_page=100 --hostname github.com"
		closed   = `{"closed_by":{"login":"lead"}}`
		// Two pages: the closer's marker is on the second.
		pages = `[{"user":{"login":"someone"},"body":"combined into #9"}][{"user":{"login":"lead"},"body":"combined into #2"}]`
	)
	for _, tc := range []struct {
		name    string
		answers map[string]string
		calls   []string
		want    reconcile.Result
		errs    string
	}{
		{"the closer's marker", map[string]string{issue: closed, comments: pages}, []string{issue, comments}, reconcile.Result{Outcome: reconcile.Into, Into: 2}, ""},
		{"no closer", map[string]string{issue: `{"closed_by":null}`, comments: pages}, []string{issue}, reconcile.Result{Outcome: reconcile.None}, ""},
		{"its comments unread", map[string]string{issue: closed}, []string{issue, comments}, reconcile.Result{Outcome: reconcile.Unread},
			"swarm: reconcile: gh api repos/o/r/issues/7/comments?per_page=100 failed (exit 1)\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			host, errs := &combinedIntoTestHost{answers: tc.answers}, &bytes.Buffer{}
			got, err := combinedInto(errs, host, "https://github.com/o/r/pull/7")
			if err != nil || got != tc.want || errs.String() != tc.errs {
				t.Errorf("combinedInto = %+v, %v, stderr %q; want %+v and %q", got, err, errs, tc.want, tc.errs)
			}
			if !slices.Equal(host.calls, tc.calls) {
				t.Errorf("gh calls %q; want %q", host.calls, tc.calls)
			}
		})
	}
}
