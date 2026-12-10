package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// readerGraphBoard makes a project with a board under docs/, one file per item: items maps a path
// under docs/ to its front-matter lines. It returns the project.
func readerGraphBoard(t *testing.T, items map[string][]string) string {
	t.Helper()
	proj := t.TempDir()
	for path, lines := range items {
		f := filepath.Join(proj, "docs", path)
		if err := os.MkdirAll(filepath.Dir(f), 0o700); err != nil {
			t.Fatal(err)
		}
		text := "---\n" + strings.Join(lines, "\n") + "\n---\n\n# " + path + "\n"
		if err := os.WriteFile(f, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return proj
}

// readerGraphRun runs `_reader <args>` on proj's board, with settings as SWARMDEV_CFG_ pairs, through
// the binary's table as main does, and gives the exit code, stdout and stderr. The board has no git:
// no form here reaches its history.
func readerGraphRun(proj string, settings []setting, args ...string) (int, string, string) {
	var out, errs strings.Builder
	c := &call{stdin: strings.NewReader(""), stdout: &out, stderr: &errs, store: store.Files{},
		frame: frame{project: proj, board: proj + "/docs", settings: settings}}
	return run(entries, append([]string{"_reader"}, args...), c), out.String(), errs.String()
}

// The board most rows read: a done story, an open one, a hand step, a blocked story on each, a lead
// story blocked by hand and a story on it, stories that cost money, and a split epic with an open child.
func readerGraphItems() map[string][]string {
	return map[string][]string{
		"stories/done.md":     {"status: done", "kind: code"},
		"stories/open.md":     {"status: ready", "kind: code"},
		"stories/on-open.md":  {"status: blocked", "kind: code", "depends_on: [open]"},
		"stories/on-done.md":  {"status: blocked", "kind: code", "depends_on: [done]"},
		"stories/on-step.md":  {"status: blocked", "kind: code", "depends_on: [operator:x]"},
		"stories/by-hand.md":  {"status: blocked", "kind: lead"},
		"stories/on-lead.md":  {"status: blocked", "kind: code", "depends_on: [by-hand]"},
		"stories/money.md":    {"status: ready", "kind: code", "costs: money"},
		"stories/maybe.md":    {"status: review", "kind: code", "costs:", "  - Maybe"},
		"stories/on-money.md": {"status: review", "kind: code", "costs: none", "depends_on: [money]"},
		"epics/split.md":      {"status: split"},
		"epics/child.md":      {"status: active", "parent: split"},
		"stories/in-child.md": {"status: ready", "kind: code", "epic: child"},
	}
}

// If a form answered fewer or more lines than it was given arguments, or out of their order, bash's
// batched loops (waiting_on_user, epic_holding_deps, prs_held) would pin each answer on the wrong item;
// if a yes-or-no form printed anything but yes or no, open_item and dep_holds would read it wrong. Each
// row's want is what bash's function of the same name printed for each argument on this board,
// run before the port (blocked_why's reasons and costs_value's values as status --all and merge show them).
func TestReaderGraphForms(t *testing.T) {
	proj := readerGraphBoard(t, readerGraphItems())
	s := func(slug string) string { return proj + "/docs/stories/" + slug + ".md" }
	e := func(slug string) string { return proj + "/docs/epics/" + slug + ".md" }
	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{"blocked-why: open, done, a hand step, by hand, on a lead story", []string{"blocked-why", s("on-open"), s("on-done"), s("on-step"), s("by-hand"), s("on-lead")},
			"by open\nits depends_on is finished: swarm.sh unblock readies it\nby operator:x, which no agent builds\nby hand: no depends_on\nby by-hand, which no agent builds\n"},
		{"open-deps: each list on its own line, an empty one empty", []string{"open-deps", "done open", "", "operator:x done gone"},
			"open\n\noperator:x\n"},
		{"open-parents: a story's open parents, a hand step never one", []string{"open-parents", s("on-open"), s("on-step"), s("on-done")},
			"open\n\n\n"},
		{"open-item: open, done, gone, a split epic with an open child", []string{"open-item", s("open"), s("done"), s("gone"), e("split")},
			"yes\nno\nno\nyes\n"},
		{"has-child-epics: a parent, and an epic with no child", []string{"has-child-epics", "split", "child"},
			"yes\nno\n"},
		{"epic-after-only: an epic with an open story is not", []string{"epic-after-only", e("child")},
			"no\n"},
		{"money-walk: money, a block list's Maybe, a story stacked on money, none", []string{"money-walk", "money", "maybe", "on-money", "open"},
			"money costs money\nmaybe has costs: maybe, not money or none\nmoney costs money\n\n"},
		{"costs-value: money, a block list, none, unreadable", []string{"costs-value", s("money"), s("maybe"), s("on-money"), s("gone")},
			"money\nmaybe\nnone\nunreadable\n"},
	} {
		code, out, errs := readerGraphRun(proj, nil, tc.args...)
		if code != 0 || out != tc.want || errs != "" {
			t.Errorf("%s: code %d, stdout %q, stderr %q; want 0, %q, nothing", tc.name, code, out, errs, tc.want)
		}
	}
}

// If money-walk stopped lifting every hold under merge = agent and merge_costs = on (costs_lifted), a
// PR swarm.sh merge merges would still show as waiting on the user; if money-why lifted it too, pr_held
// raw (merge_hold's read) would lose the why it records. If costs-money printed a line, or turned its
// exit round, costs_money would read every story the wrong way.
func TestReaderGraphMoney(t *testing.T) {
	proj := readerGraphBoard(t, readerGraphItems())
	lifted := []setting{{key: mergeKey, value: "agent"}, {key: mergeCostsKey, value: "on"}}
	for _, tc := range []struct {
		name     string
		settings []setting
		args     []string
		code     int
		want     string
	}{
		{"money-walk under costs_lifted", lifted, []string{"money-walk", "money", "on-money"}, 0, "\n\n"},
		{"money-walk under merge = agent alone", lifted[:1], []string{"money-walk", "money"}, 0, "money costs money\n"},
		{"money-why under costs_lifted", lifted, []string{"money-why", "money", "on-money"}, 0, "money costs money\nmoney costs money\n"},
		{"costs-money on money", nil, []string{"costs-money", proj + "/docs/stories/money.md"}, 0, ""},
		{"costs-money on none", nil, []string{"costs-money", proj + "/docs/stories/on-money.md"}, readerGraphNotMoney, ""},
		{"costs-money on an epic", nil, []string{"costs-money", proj + "/docs/epics/child.md"}, readerGraphNotMoney, ""},
	} {
		code, out, errs := readerGraphRun(proj, tc.settings, tc.args...)
		if code != tc.code || out != tc.want || errs != "" {
			t.Errorf("%s: code %d, stdout %q, stderr %q; want %d, %q, nothing", tc.name, code, out, errs, tc.code, tc.want)
		}
	}
}

// If a read that fails stopped the answers, or left stderr empty, bash's callers would lose the board's
// other answers, or the error bash printed for it; if it changed the exit, a wrapper would take its
// fail-closed answer for a board it can read. A story file with mode 000 reads as no value, as bash's
// fm did after printing sed's error.
func TestReaderGraphReadErrors(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads a file with mode 000")
	}
	proj := readerGraphBoard(t, map[string][]string{
		"stories/shut.md": {"status: done", "kind: code"},
		"stories/on.md":   {"status: blocked", "kind: code", "depends_on: [shut]"},
	})
	shut := proj + "/docs/stories/shut.md"
	if err := os.Chmod(shut, 0); err != nil {
		t.Fatal(err)
	}
	code, out, errs := readerGraphRun(proj, nil, "open-deps", "shut", "")
	wantErr := "swarm: _reader open-deps: open " + shut + ": permission denied\n"
	if code != 0 || out != "shut\n\n" || errs != wantErr {
		t.Errorf("code %d, stdout %q, stderr %q; want 0, %q, %q", code, out, errs, "shut\n\n", wantErr)
	}
}

// If a graph form took no argument as a call, a batched loop that passed none would read an empty
// answer as an item's; if costs-money took two files, it would answer for one alone. Each must stop
// in one line with exitUsage and print nothing on stdout.
func TestReaderGraphRefusals(t *testing.T) {
	proj := readerGraphBoard(t, readerGraphItems())
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"blocked-why"}, "swarm: _reader blocked-why takes one or more arguments, one line of answer for each, and was given none\n"},
		{[]string{"open-item"}, "swarm: _reader open-item takes one or more arguments, one line of answer for each, and was given none\n"},
		{[]string{"costs-money"}, "swarm: _reader costs-money takes one item file, and was given 0\n"},
		{[]string{"costs-money", "a", "b"}, "swarm: _reader costs-money takes one item file, and was given 2\n"},
	} {
		code, out, errs := readerGraphRun(proj, nil, tc.args...)
		if code != exitUsage || out != "" || errs != tc.want {
			t.Errorf("%v: code %d, stdout %q, stderr %q; want %d, nothing, %q", tc.args, code, out, errs, exitUsage, tc.want)
		}
	}
}
