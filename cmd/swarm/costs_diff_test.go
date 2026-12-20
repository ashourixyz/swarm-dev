package main

import (
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// costsDiffMoney is a board PR's diff that turns a story's costs: money to none, and costsDiffTitle one
// that changes no costs: line.
const (
	costsDiffHead  = "diff --git a/docs/stories/t.md b/docs/stories/t.md\n--- a/docs/stories/t.md\n+++ b/docs/stories/t.md\n@@ -2,3 +2,3 @@\n status: review\n"
	costsDiffMoney = costsDiffHead + "-costs: money\n+costs: none\n"
	costsDiffTitle = costsDiffHead + "-title: a\n+title: b\n"
)

// costsDiffBroken is a stdin that gives part of a diff and then fails, and a stdout that takes nothing.
type costsDiffBroken struct{ given io.Reader }

func (b costsDiffBroken) Read(p []byte) (int, error) {
	if n, err := b.given.Read(p); err == nil {
		return n, nil
	}
	return 0, errors.New("input/output error")
}

func (costsDiffBroken) Write([]byte) (int, error) { return 0, errors.New("closed pipe") }

// If the entry printed other than the path and a newline for a changed costs: line, or anything for a
// diff with none, or exited other than 0, merge's costs: hold would name another file, hold a PR it
// should not or miss one, so this goes red.
func TestCostsDiffPrintsThePath(t *testing.T) {
	for _, c := range []struct{ diff, want string }{
		{costsDiffMoney, "docs/stories/t.md\n"}, {costsDiffTitle, ""}, {"", ""},
	} {
		got := runFixture(t, handoff("", ""), c.diff, "_costs-diff")
		if got.code != 0 || got.stdout != c.want || got.stderr != "" || len(got.writes) != 0 {
			t.Errorf("_costs-diff on %q: exit %d, stdout %q, stderr %q, writes %q; want exit 0, stdout %q and nothing else",
				c.diff, got.code, got.stdout, got.stderr, got.writes, c.want)
		}
	}
}

// If the entry took an argument (a diff's path, say) in silence, it would read an empty stdin as a diff
// with no costs: line, so this goes red.
func TestCostsDiffRefusesAnArgument(t *testing.T) {
	got := runFixture(t, handoff("", ""), costsDiffMoney, "_costs-diff", "x.diff")
	// Written out here, not taken from costs_diff.go, so a change there goes red.
	want := "swarm: _costs-diff takes no argument, the diff on stdin, and was given 1 argument(s)\n"
	if got.code != exitUsage || got.stdout != "" || got.stderr != want {
		t.Errorf("exit %d, stdout %q, stderr %q; want %d, nothing, %q", got.code, got.stdout, got.stderr, exitUsage, want)
	}
}

// If the entry exited 0 when stdin failed part-way, or when stdout took no path, merge would read no
// costs: change and merge a PR the user must see, so this goes red.
func TestCostsDiffFailsWhenAStreamFails(t *testing.T) {
	for _, c := range []struct {
		name   string
		stdin  io.Reader
		stdout io.Writer
		want   string
	}{
		{"stdin", costsDiffBroken{strings.NewReader(costsDiffHead)}, io.Discard, "swarm: _costs-diff cannot read the diff: input/output error\n"},
		{"stdout", strings.NewReader(costsDiffMoney), costsDiffBroken{}, "swarm: _costs-diff cannot print the path: closed pipe\n"},
	} {
		var errs strings.Builder
		code := costsDiff(&call{stdin: c.stdin, stdout: c.stdout, stderr: &errs, store: store.Files{}})
		if code != 1 || errs.String() != c.want {
			t.Errorf("a failed %s: code %d, stderr %q; want 1, %q", c.name, code, errs.String(), c.want)
		}
	}
}
