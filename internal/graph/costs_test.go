package graph

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/unblockscan"
)

// The folder and file under testdata/costs/. expected.tsv holds what bin/lib/board.sh printed for
// each call (record.sh wrote it): <function> TAB <argument> TAB <merge> TAB <merge_costs> TAB
// <exit status> TAB <stdout>, the argument and stdout Go-quoted without their quotes.
// The bash's answers were recorded before the port by record.sh, since deleted. Its text and header are at
// git show v0.49.1:internal/graph/testdata/costs/record.sh
const (
	costsTestDir        = "testdata/costs"
	costsUnreadableItem = "stories/unreadable.md"
)

// The functions a row names.
const (
	costsFnValue = "costs_value"
	costsFnMoney = "costs_money"
	costsFnWalk  = "money_walk"
)

// costsRow is one recorded call.
type costsRow struct {
	fn, arg, merge, mergeCosts string
	status                     int
	stdout                     string
}

// costsNewProject is a temp copy of the costs fixture board, with its state files where the Reader
// looks and stories/unreadable.md made unreadable, as record.sh makes it.
func costsNewProject(t *testing.T) project {
	t.Helper()
	root := t.TempDir()
	copyTree(t, filepath.Join(costsTestDir, boardDir), filepath.Join(root, boardDir))
	copyTree(t, filepath.Join(costsTestDir, stateFolder), filepath.Join(root, ".swarm", "board-state"))
	if err := os.Chmod(filepath.Join(root, boardDir, costsUnreadableItem), 0); err != nil {
		t.Fatal(err)
	}
	return project{root: root, r: frontmatter.Reader{Store: store.Files{}, Board: filepath.Join(root, boardDir), ProjectDir: root}}
}

// costsBoard is the MoneyBoard money_walk reads under the two settings, with open_item from
// unblockscan.Opener over the same board.
func costsBoard(t *testing.T, p project, merge, mergeCosts string) MoneyBoard {
	t.Helper()
	o, err := unblockscan.NewOpener(unblockscan.Board{Reader: p.r})
	if err != nil {
		t.Fatal(err)
	}
	return MoneyBoard{Reader: p.r, Merge: merge, MergeCosts: mergeCosts, Open: o.OpenItem}
}

// costsAnswer is the Go's stdout and exit status for one row, as bash would print them, and the
// walk's error.
func costsAnswer(t *testing.T, p project, c costsRow) (stdout string, status int, err error) {
	t.Helper()
	item := p.r.Board + "/" + c.arg
	switch c.fn {
	case costsFnValue:
		return CostsValue(p.r, item) + "\n", 0, nil
	case costsFnMoney:
		if CostsMoney(p.r, item) {
			return "", 0, nil
		}
		return "", 1, nil
	case costsFnWalk:
		why, err := MoneyWalk(costsBoard(t, p, c.merge, c.mergeCosts), c.arg)
		if why != "" {
			why += "\n"
		}
		return why, 0, err
	}
	t.Fatalf("unknown function %q", c.fn)
	return "", 0, nil
}

func costsReadRows(t *testing.T) []costsRow {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(costsTestDir, expectedTSV))
	if err != nil {
		t.Fatal(err)
	}
	unquote := func(s string) string {
		v, err := strconv.Unquote(`"` + s + `"`)
		if err != nil {
			t.Fatalf("%s: %q: %v", expectedTSV, s, err)
		}
		return v
	}
	var rows []costsRow
	for _, l := range strings.Split(strings.TrimSuffix(string(b), "\n"), "\n") {
		f := strings.Split(l, "\t")
		if len(f) != 6 {
			t.Fatalf("%s: a row with %d fields: %q", expectedTSV, len(f), l)
		}
		status, err := strconv.Atoi(f[4])
		if err != nil {
			t.Fatalf("%s: status %q: %v", expectedTSV, f[4], err)
		}
		rows = append(rows, costsRow{fn: f[0], arg: unquote(f[1]), merge: f[2], mergeCosts: f[3], status: status, stdout: unquote(f[5])})
	}
	return rows
}

// costsRootSkips says whether c needs a file root can read to be unreadable, under root.
func costsRootSkips(c costsRow) bool {
	return os.Geteuid() == 0 && strings.Contains(c.arg, "unreadable")
}

// TestCostsRecorded: the Go prints what bash printed, and exits as it did, for every row of
// expected.tsv. If someone counts an epic's costs:, cleans a value differently, walks depth first,
// walks a parent that is done or not a plain slug, stops the walk early or lifts the hold under the
// wrong settings, the row for the fixture that shows it goes red. Only the walk that reaches the
// unreadable story through Open (unreadable-child) may return an error.
func TestCostsRecorded(t *testing.T) {
	p := costsNewProject(t)
	seen := map[string]int{}
	for _, c := range costsReadRows(t) {
		if costsRootSkips(c) {
			t.Logf("skipped as root: %s %q", c.fn, c.arg)
			continue
		}
		seen[c.fn]++
		out, status, err := costsAnswer(t, p, c)
		if out != c.stdout || status != c.status {
			t.Errorf("%s %q (merge %s, merge_costs %s) = %q, status %d; bash printed %q, status %d",
				c.fn, c.arg, c.merge, c.mergeCosts, out, status, c.stdout, c.status)
		}
		if wantErr := c.arg == "unreadable-child"; (err != nil) != wantErr {
			t.Errorf("%s %q: error %v; want an error: %t", c.fn, c.arg, err, wantErr)
		}
	}
	for _, fn := range []string{costsFnValue, costsFnMoney, costsFnWalk} {
		if seen[fn] == 0 {
			t.Errorf("%s has no row in %s", fn, expectedTSV)
		}
	}
}

// TestCostsEveryFixtureRecorded: each item under testdata/costs/board has a costs_value, a costs_money
// and a money_walk row, so a fixture added without its rows fails here, not by passing unread.
func TestCostsEveryFixtureRecorded(t *testing.T) {
	have := map[string]bool{}
	for _, c := range costsReadRows(t) {
		have[c.fn+" "+c.arg] = true
	}
	dir := filepath.Join(costsTestDir, boardDir)
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		for _, want := range []string{costsFnValue + " " + rel, costsFnMoney + " " + rel, costsFnWalk + " " + strings.TrimSuffix(d.Name(), itemSuffix)} {
			if !have[want] {
				t.Errorf("no row %q", want)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// TestCostsNamedCases: the cases the story names, for each function, with the stdout and status bash
// printed (bash 3.2, macOS, 2026-12-10), so a bad re-record of expected.tsv cannot change them.
func TestCostsNamedCases(t *testing.T) {
	p := costsNewProject(t)
	value := func(item, out string) costsRow { return costsRow{costsFnValue, item, "-", "-", 0, out} }
	money := func(item string, status int) costsRow { return costsRow{costsFnMoney, item, "-", "-", status, ""} }
	walk := func(slugs, merge, mergeCosts, out string) costsRow {
		return costsRow{costsFnWalk, slugs, merge, mergeCosts, 0, out}
	}
	cases := []struct {
		name string
		costsRow
	}{
		{"costs_value: costs missing", value("stories/no-costs.md", "\n")},
		{"costs_value: none", value("stories/none.md", "none\n")},
		{"costs_value: money", value("stories/money.md", "money\n")},
		{"costs_value: an unknown value", value("stories/unknown.md", "maybe\n")},
		{"costs_value: an unreadable file", value(costsUnreadableItem, "unreadable\n")},
		{"costs_value: a file that is gone", value("stories/gone.md", "unreadable\n")},
		{"costs_value: an epic's is read", value("epics/epic-money.md", "money\n")},
		{"costs_value: a block list", value("stories/block.md", "money\n")},
		{"costs_value: a story's one is cleaned", value("stories/bracket.md", "money\n")},
		{"costs_money: costs missing", money("stories/no-costs.md", 1)},
		{"costs_money: none", money("stories/none.md", 1)},
		{"costs_money: money", money("stories/money.md", 0)},
		{"costs_money: an unknown value", money("stories/unknown.md", 0)},
		{"costs_money: an unreadable file", money(costsUnreadableItem, 0)},
		{"costs_money: an epic's money is ignored", money("epics/epic-money.md", 1)},
		{"costs_money: an epic's unknown value is ignored", money("epics/epic-unknown.md", 1)},
		{"money_walk: costs missing", walk("no-costs", "human", "off", "")},
		{"money_walk: none", walk("none", "human", "off", "")},
		{"money_walk: money", walk("money", "human", "off", "money costs money\n")},
		{"money_walk: an unknown value", walk("unknown", "human", "off", "unknown has costs: maybe, not money or none\n")},
		{"money_walk: an unreadable file", walk("unreadable", "human", "off", "unreadable has costs: unreadable, not money or none\n")},
		{"money_walk: an epic with costs is no story", walk("epic-money", "human", "off", "")},
		{"money_walk: an epic parent is not walked", walk("epic-child", "human", "off", "")},
		{"money_walk: a stacked money hold two deep", walk("stack-child", "human", "off", "stack-root costs money\n")},
		{"money_walk: two deep through the state file's stacked_on", walk("state-child", "human", "off", "stack-root costs money\n")},
		{"money_walk: breadth first", walk("bfs-child", "human", "off", "bfs-b has costs: maybe, not money or none\n")},
		{"money_walk: a done parent is not walked", walk("done-child", "human", "off", "")},
		{"money_walk: a parent the state file marks done is not walked", walk("state-done-child", "human", "off", "")},
		{"money_walk: a parent that is not a plain slug is not walked", walk("slug-child", "human", "off", "")},
		{"money_walk: a cycle ends", walk("cycle-a", "human", "off", "")},
		{"money_walk: a tab does not split", walk("none\tmoney", "human", "off", "")},
		{"money_walk: a newline splits", walk("none\nmoney", "human", "off", "money costs money\n")},
		{"money_walk: lifted under agent and on", walk("stack-child", "agent", "on", "")},
		{"money_walk: held under agent and off", walk("stack-child", "agent", "off", "stack-root costs money\n")},
		{"money_walk: held under human and on", walk("stack-child", "human", "on", "stack-root costs money\n")},
	}
	rows := costsReadRows(t)
	for _, c := range cases {
		if costsRootSkips(c.costsRow) {
			t.Logf("skipped as root: %s", c.name)
			continue
		}
		if out, status, _ := costsAnswer(t, p, c.costsRow); out != c.stdout || status != c.status {
			t.Errorf("%s: %s %q = %q, status %d; want %q, status %d", c.name, c.fn, c.arg, out, status, c.stdout, c.status)
		}
		if !slices.Contains(rows, c.costsRow) {
			t.Errorf("%s: expected.tsv has no row %+v", c.name, c.costsRow)
		}
	}
}

// TestCostsOutsideASCII: bytes outside ASCII, where bash's answer turns on the awk and the locale, so
// expected.tsv (the C locale) cannot hold them, and the Go takes the side that holds. If someone reads
// a line that is not UTF-8 as text, checks the lines after the front matter, ends a costs: list at a
// line indented with a Unicode space, skips a line a Unicode space makes blank, or holds a story for a
// UTF-8 comment, a case goes red. Each case names what the awks gave on 2026-12-10: macOS's awk
// 20200816 under en_GB.UTF-8, and mawk 1.3.4 under C.UTF-8 and C. No gawk was to hand.
func TestCostsOutsideASCII(t *testing.T) {
	p := costsNewProject(t)
	cases := []struct{ name, text, want string }{
		{"not UTF-8 in a costs: comment: macOS's awk fails, mawk reads none", "---\ncosts: none # \xff money\n---\n", "unreadable"},
		{"not UTF-8 before the front matter: macOS's awk fails", "\xff title\n---\ncosts: none\n---\n", "unreadable"},
		{"not UTF-8 in another key: macOS's awk fails", "---\nstatus: re\xffady\ncosts: none\n---\n", "unreadable"},
		{"not UTF-8 after the front matter: no awk reads it", "---\ncosts: none\n---\nbody \xff\n", "none"},
		{"a list line indented with an em space: macOS's awk and mawk end the list, an awk whose [[:space:]] holds it joins it",
			"---\ncosts: none\n\u2003- money\n---\n", "none\u2003money"},
		{"a no-break space before a comment: macOS's awk skips the line, mawk keeps the space", "---\ncosts: none\n \u00a0# a note\n---\n", "none\u00a0"},
		{"a UTF-8 comment: every awk cuts it", "---\ncosts: none # co\u00fbt\n---\n", "none"},
	}
	for i, c := range cases {
		f := filepath.Join(p.r.Board, "stories", "outside-ascii-"+strconv.Itoa(i)+itemSuffix)
		if err := os.WriteFile(f, []byte(c.text), 0o644); err != nil {
			t.Fatal(err)
		}
		if got := CostsValue(p.r, f); got != c.want {
			t.Errorf("%s: CostsValue = %q; want %q", c.name, got, c.want)
		}
		if got, want := CostsMoney(p.r, f), c.want != costsNone; got != want {
			t.Errorf("%s: CostsMoney = %t; want %t", c.name, got, want)
		}
	}
}

// TestCostsReadFailure: where a read fails, the Go holds at least as much as bash. If someone reads a
// directory as no costs, lets an Open that fails drop the parent, or walks with no Open at all, a
// case goes red. A walk that reached an unreadable parent gives bash's answer and the error.
func TestCostsReadFailure(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads a file with mode 000")
	}
	p := costsNewProject(t)
	dir := filepath.Join(p.r.Board, "stories", "folder.md")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if got := CostsValue(p.r, dir); got != "unreadable" {
		t.Errorf("CostsValue of a directory = %q; want \"unreadable\"", got)
	}
	if !CostsMoney(p.r, dir) {
		t.Error("CostsMoney of a directory = false; want true (it fails closed)")
	}

	m := costsBoard(t, p, "human", "off")
	why, err := MoneyWalk(m, "unreadable-child")
	if why != "unreadable has costs: unreadable, not money or none" || err == nil {
		t.Errorf("MoneyWalk(unreadable-child) = %q, %v; want the unreadable hold and an error", why, err)
	}

	failed := errors.New("open_item failed")
	m.Open = func(string) (bool, error) { return false, failed }
	why, err = MoneyWalk(m, "done-child")
	if why != "done-parent costs money" || !errors.Is(err, failed) {
		t.Errorf("MoneyWalk(done-child) with Open failing = %q, %v; want the parent walked and Open's error", why, err)
	}

	m.Open = nil
	if why, err := MoneyWalk(m, "money"); why != "" || !errors.Is(err, errMoneyNoOpen) {
		t.Errorf("MoneyWalk with no Open = %q, %v; want \"\" and errMoneyNoOpen", why, err)
	}
	m.Merge, m.MergeCosts = moneyMergeAgent, moneyLiftOn
	if why, err := MoneyWalk(m, "money"); why != "" || err != nil {
		t.Errorf("MoneyWalk lifted, with no Open = %q, %v; want \"\" and no error: a lifted walk reads nothing", why, err)
	}
}

// TestCostsLifted pins costs_lifted: only merge = agent with merge_costs = on lifts a money hold. If
// it lifts under merge = human, a costs: money PR under an HLD merge grant merges unheld.
func TestCostsLifted(t *testing.T) {
	for _, tc := range []struct {
		merge, costs string
		want         bool
	}{
		{"agent", "on", true},
		{"agent", "off", false},
		{"agent", "", false},
		{"human", "on", false},
		{"human", "off", false},
		{"", "on", false},
	} {
		if got := CostsLifted(tc.merge, tc.costs); got != tc.want {
			t.Errorf("CostsLifted(%q, %q) = %v, want %v", tc.merge, tc.costs, got, tc.want)
		}
	}
}
