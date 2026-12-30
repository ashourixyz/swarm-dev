package unblockscan

import (
	"os/exec"
	"slices"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/graph"
)

// goldenRows are Scan's rows for the rules board, recorded against the last bash that ran unblock's own
// loop (58e271b34^): it readied every story here but zchain, which it asked stacked_on about and left,
// and stacked on rev. It readied no story that is not here.
var goldenRows = []Row{
	{"afteronly", ""}, {"free", ""}, {"held", ""}, {"hist", ""}, {"split-closed", ""}, {"stacked-gone", ""},
	{"stacked", "rev"}, {"zchain", "free"},
}

// goldenBoard is the rules board, one story for each rule. unblock readies free (its dep is gone),
// split-closed (its dep is a split epic whose child is done), stacked-gone (its stacked_on overlay names a
// gone story), stacked (its overlay names rev, in review with a PR, so it starts stacked on rev), afteronly
// (its dep is an epic with only an after: story open), hist (likewise, with no story counted in the epic,
// so the history decides: none, so planned) and held (held_by: with no worktree, so dropped). It leaves
// waits (an open dep), epicwait (its epic waits on an open epic), split-open (a split epic with an open
// child), handstep (a dep that is no slug), nodeps and every story not blocked. It asks stacked_on about
// zchain, whose dep free it readied earlier in the run, and leaves it, as free has no PR.
var goldenBoard = files{
	st + "README.md":    "# the board\n",
	ep + "e1.md":        item("status: active"),
	st + "free.md":      item("status: blocked", "epic: e1", "depends_on: [gone-dep]"),
	st + "ready-one.md": item("status: ready", "epic: e1", "depends_on: [gone-dep]"),
	st + "waits.md":     item("status: blocked", "epic: e1", "depends_on: [opendep]"),
	st + "opendep.md":   item("status: blocked", "epic: e1"),
	st + "nodeps.md":    item("status: blocked", "epic: e1"),

	ep + "ew.md":       item("status: active", "depends_on: [openepic]"),
	ep + "openepic.md": item("status: active"),
	st + "oe-story.md": item("status: ready", "epic: openepic"),
	st + "epicwait.md": item("status: blocked", "epic: ew", "depends_on: [gone-dep]"),

	ep + "sp.md":           item("status: split"),
	ep + "spc.md":          item("status: active", "parent: sp"),
	st + "spc-story.md":    item("status: ready", "epic: spc"),
	st + "split-open.md":   item("status: blocked", "depends_on: [sp]"),
	ep + "sp2.md":          item("status: split"),
	ep + "sp2c.md":         item("status: done", "parent: sp2"),
	st + "split-closed.md": item("status: blocked", "depends_on: [sp2]"),

	st + "rev.md":          item("status: review", "epic: e1", "prs: https://github.com/o/r/pull/1"),
	st + "stacked.md":      item("status: blocked", "epic: e1"),
	ov + "stacked":         "stacked_on: rev\n",
	st + "stacked-gone.md": item("status: blocked", "epic: e1"),
	ov + "stacked-gone":    "stacked_on: [gone-dep]\n",
	st + "handstep.md":     item("status: blocked", "epic: e1", "depends_on: [operator:planted-proof]"),

	ep + "ao.md":        item("status: active"),
	st + "ao-done.md":   item("status: done", "epic: ao"),
	st + "ao-lead.md":   item("status: blocked", "kind: lead", "epic: ao", "after: ao"),
	st + "afteronly.md": item("status: blocked", "depends_on: [ao]"),
	ep + "hep.md":       item("status: active"),
	st + "hep-lead.md":  item("status: blocked", "kind: lead", "epic: hep", "after: [hep]"),
	st + "hist.md":      item("status: blocked", "depends_on: [hep]"),

	st + "held.md":   item("status: blocked", "epic: e1", "depends_on: [gone-dep]", "held_by: other", "prs: https://github.com/o/r/pull/2"),
	st + "zchain.md": item("status: blocked", "epic: e1", "depends_on: [free]"),
}

// TestGolden scans goldenBoard in a git repo with no commit, with the real store, git and history read.
// If Scan leaves out a story bash readied, or names one bash skipped before stacked_on, this goes red.
func TestGolden(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	b := board(t, goldenBoard, nil)
	if out, err := exec.Command("git", "-C", b.Reader.ProjectDir, "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
	b.Planned = graph.Graph{Reader: b.Reader, Repo: git.Repo{}}.EpicPlanned
	rows, err := Scan(b)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(rows, goldenRows) {
		t.Errorf("rows = %q, want %q", rows, goldenRows)
	}
}
