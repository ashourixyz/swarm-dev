package merge

import (
	"strings"
	"testing"
)

// The PR's own removals (dropped_owncut.go), on real repos built as dropped_test.go builds them.

// droppedWith is f with line after the line named at.
func droppedWith(f, at, line string) string {
	return strings.Replace(f, "\n"+at+"\n", "\n"+at+"\n"+line+"\n", 1)
}

// A stacked build's own commit deleted its parent's line outright, the parent's squash then brought
// the line to main, and the build's merge of main kept the deletion (#1083's shape). If droppedOwnCut
// were not run, or counted the parent's commit that added the line, the line would print. Main then
// adds a second copy, which a later merge drops: if a removal counted from a parent holding fewer
// copies than that merge's base side, it would not print; if one removal cleared every merge's copy,
// neither would.
func TestDroppedCheckOwnCutBeforeTheMerge(t *testing.T) {
	const line = "the parent's own line, which the child deletes"
	r := droppedStart(t)
	r.on("pr")
	r.commit("the parent's line", "f", droppedAfter(line, "two"))
	r.git("checkout", "-q", "-b", "child", "pr")
	r.commit("the child deletes it", "f", droppedF("three-child"))
	r.squash("pr")
	r.on("child")
	r.resolve("main", "f", droppedF("three-child"))
	r.expect("a line the build's own commit deleted before the merge: nothing", nil, 0, "main", "child")

	r.commit("the child's own line", "f", droppedWith(droppedF("three-child"), "ten", "child-added"))
	r.on("main")
	r.commit("main adds the line again", "f", droppedWith(droppedAfter(line, "two"), "ten", line))
	r.on("child")
	m2 := r.resolve("main", "f", droppedWith(droppedF("three-child"), "ten", "child-added"))
	r.expect("main then adds a copy the build never held: that copy prints", []string{droppedSeven(m2) + " f: " + line}, 1,
		"main", "child")
}

// A merge dropped main's line, a later commit of the PR's own put it back, and another took it out
// again (#1649's shape). If droppedOwnCut were not run, the line would print for the merge.
func TestDroppedCheckOwnCutAfterTheMerge(t *testing.T) {
	r := droppedStart(t)
	r.conflict()
	r.resolve("main", "f", droppedF("three-pr", "three-main"))
	r.commit("put it back", "f", droppedF("three-pr", "three-main", "main-added"))
	r.commit("take it out again", "f", droppedF("three-pr", "three-main"))
	r.expect("a dropped line put back and taken out again in a commit of the PR's own: nothing", nil, 0, "main", "pr")
}

// Main's side holds two copies of a line, the merge drops both, and the PR puts one back and takes it
// out again. If a removal counted from a parent holding fewer copies than main's side, one copy would
// clear; if a removal cleared every copy, none would print.
func TestDroppedCheckOwnCutFewerThanTheBase(t *testing.T) {
	const line = "main-added"
	r := droppedStart(t)
	r.commit("main's two copies", "f", droppedAfter(line, "two", "seven"))
	r.on("pr")
	r.commit("pr's three", "f", droppedF("three-pr"))
	m := r.resolve("main", "f", droppedF("three-pr"))
	r.commit("put one back", "f", droppedWith(droppedF("three-pr"), "two", line))
	r.commit("take it out again", "f", droppedF("three-pr"))
	dropped := droppedSeven(m) + " f: " + line
	r.expect("a removal from a parent short of main's copies: both print", []string{dropped, dropped}, 1, "main", "pr")
}

// A merge drops main's line and the PR's own commit removes another line. If a removal of any line
// cleared the dropped one, nothing would print.
func TestDroppedCheckOwnCutOtherLine(t *testing.T) {
	r := droppedStart(t)
	r.conflict()
	m := r.resolve("main", "f", droppedF("three-pr", "three-main"))
	r.commit("take out eleven", "f", strings.Replace(droppedF("three-pr", "three-main"), "eleven\n", "", 1))
	r.expect("a real drop, with the PR's own commit removing another line: it prints",
		[]string{droppedSeven(m) + " f: main-added"}, 1, "main", "pr")
}

// Main's side holds two copies of a line and the merge drops both. The PR puts both back, takes one
// out from a parent holding both, then the other from a parent holding one. If a removal cleared more
// copies than it removed, neither would print; if the second counted, neither would either.
func TestDroppedCheckOwnCutOneCopyEach(t *testing.T) {
	const line = "main-added"
	r := droppedStart(t)
	r.commit("main's two copies", "f", droppedAfter(line, "two", "seven"))
	r.on("pr")
	r.commit("pr's three", "f", droppedF("three-pr"))
	m := r.resolve("main", "f", droppedF("three-pr"))
	r.commit("put both back", "f", droppedWith(droppedWith(droppedF("three-pr"), "two", line), "seven", line))
	r.commit("take one out", "f", droppedWith(droppedF("three-pr"), "two", line))
	r.commit("take the other out", "f", droppedF("three-pr"))
	r.expect("two copies dropped, one removal from a parent holding both: one prints",
		[]string{droppedSeven(m) + " f: " + line}, 1, "main", "pr")
}

// A stacked build's own commit deletes its parent's line, a later commit of its own adds it back, and
// its merge of main after the parent's squash drops it. If a removal stood after the line came back,
// nothing would print.
func TestDroppedCheckOwnCutUndone(t *testing.T) {
	const line = "the parent's own line, which the child deletes and adds back"
	r := droppedStart(t)
	r.on("pr")
	r.commit("the parent's line", "f", droppedAfter(line, "two"))
	r.git("checkout", "-q", "-b", "child", "pr")
	r.commit("the child deletes it", "f", droppedF("three-child"))
	r.commit("the child adds it back", "f", droppedWith(droppedF("three-child"), "two", line))
	r.squash("pr")
	r.on("child")
	m := r.resolve("main", "f", droppedF("three-child"))
	r.expect("a line the build deleted and added back, which its merge dropped: it prints",
		[]string{droppedSeven(m) + " f: " + line}, 1, "main", "child")
}

// A stacked build's parent adds a line twice, the build's own commit extends one copy, and its merge
// of main after the parent's squash drops the other. The extended copy clears one dropped copy. If
// the same commit's removal cleared the other too, nothing would print.
func TestDroppedCheckOwnCutSpentByAnEdit(t *testing.T) {
	const line = "the parent's line, added twice"
	r := droppedStart(t)
	r.on("pr")
	r.commit("the parent's two copies", "f", droppedAfter(line, "two", "seven"))
	r.git("checkout", "-q", "-b", "child", "pr")
	childF := droppedWith(droppedWith(droppedF("three-child"), "two", line+" and extended"), "seven", line)
	r.commit("the child extends the first", "f", childF)
	r.squash("pr")
	r.on("child")
	m := r.resolve("main", "f", droppedWith(droppedF("three-child"), "two", line+" and extended"))
	r.expect("the merge drops the copy the build kept: it prints once",
		[]string{droppedSeven(m) + " f: " + line}, 1, "main", "child")
}

// main and the PR start with two copies of a line, the PR's own commit removes one, and its merge of
// main drops the other. The merge's count already lets the PR remove a copy the merge base holds. If
// that removal also cleared the dropped copy, nothing would print.
func TestDroppedCheckOwnCutCountedByTheMerge(t *testing.T) {
	const line = "a line main and the PR start with twice"
	r := droppedNewRepo(t)
	two := droppedWith(droppedAfter(line, "two"), "seven", line)
	r.commit("two copies", "f", two)
	r.git("branch", "pr")
	r.commit("main's ten", "f", strings.Replace(two, "\nten\n", "\nten-main\n", 1))
	r.on("pr")
	r.commit("pr removes one", "f", droppedAfter(line, "two"))
	m := r.resolve("main", "f", strings.Replace(droppedBase0Text(), "\nten\n", "\nten-main\n", 1))
	r.expect("the merge drops the copy the PR kept: it prints", []string{droppedSeven(m) + " f: " + line}, 1, "main", "pr")
}

// A stacked build merges its parent's branch, neither side having changed f, and the merge itself
// deletes a line of f. Limited to f, rev-list rewrites both of the merge's parents to one commit. If
// the merge were then taken for an ordinary commit, its deletion would clear the line.
func TestDroppedCheckOwnCutMergeByItsParents(t *testing.T) {
	r := droppedStart(t)
	r.on("pr")
	r.commit("the parent's g", "g", "g1\n")
	r.git("checkout", "-q", "-b", "child", "main")
	r.commit("the child's c", "c", "c1\n")
	m := r.resolve("pr", "f", strings.Replace(droppedBase0Text(), "eleven\n", "", 1))
	sq := r.squash("pr")
	r.on("child")
	r.expect("a merge of the parent's branch that deletes a base line: it prints",
		[]string{droppedSeven(m) + " f: eleven"}, 1, "main", "child", "--merged", r.git("rev-parse", "pr")+":"+sq)
}

// droppedBase0Text is f as BASE0 holds it.
func droppedBase0Text() string { return strings.Join(droppedBase0, "\n") + "\n" }

// main adds a line once, the PR adds it twice and then removes one of its own copies, and its merge of
// main drops every copy. The PR's side still held main's copy at the merge, so its removal cannot
// stand for the one dropped. If it did, nothing would print.
func TestDroppedCheckOwnCutSideHeldTheBase(t *testing.T) {
	const line = "main-added"
	r := droppedStart(t)
	r.commit("main's line", "f", droppedAfter(line, "two"))
	r.on("pr")
	r.commit("pr's two copies", "f", droppedAfter(line, "seven", "ten"))
	r.commit("pr removes one", "f", droppedAfter(line, "seven"))
	m := r.resolve("main", "f", droppedBase0Text())
	r.expect("a merge that drops the copy the PR's side kept: it prints", []string{droppedSeven(m) + " f: " + line}, 1, "main", "pr")
}

// A merge drops main's line from f, the PR renames f to g, then adds and deletes a new f holding the
// same line. If the old name's file stood for g, its deletion would clear the line g lost.
func TestDroppedCheckOwnCutOldNameReused(t *testing.T) {
	r := droppedStart(t)
	r.conflict()
	m := r.resolve("main", "f", droppedF("three-pr", "three-main"))
	r.git("mv", "f", "g")
	r.commit("rename f to g")
	r.commit("a new f", "f", "main-added\n")
	r.git("rm", "-q", "f")
	r.commit("delete the new f")
	r.expect("the line g lost, with another file at f's old name deleted: it prints",
		[]string{droppedSeven(m) + " f: main-added"}, 1, "main", "pr")
}

// A parent adds a line twice, two stacked builds each delete the first copy, one of them merges main
// after the parent's squash and drops the second, then merges the other build's branch. If a removal
// on a branch the merge neither holds nor comes before counted, the other build's deletion would clear
// the second copy.
func TestDroppedCheckOwnCutParallelBranch(t *testing.T) {
	const line = "the parent's line, added twice"
	r := droppedStart(t)
	r.on("pr")
	two := droppedAfter(line, "two", "seven")
	r.commit("the parent's two copies", "f", two)
	r.git("checkout", "-q", "-b", "other", "pr")
	firstGone := droppedWith(droppedF("three"), "seven", line)
	r.commit("the other build deletes the first", "f", firstGone)
	r.git("checkout", "-q", "-b", "child", "pr")
	r.commit("the child deletes the first", "f", strings.Replace(firstGone, "\nten\n", "\nten-child\n", 1))
	sq := r.squash("pr")
	r.on("child")
	m := r.resolve("main", "f", strings.Replace(droppedBase0Text(), "\nten\n", "\nten-child\n", 1))
	r.resolve("other", "f", strings.Replace(droppedBase0Text(), "\nten\n", "\nten-child\n", 1))
	r.expect("the second copy, lost by the merge of main: it prints",
		[]string{droppedSeven(m) + " f: " + line}, 1, "main", "child", "--merged", r.git("rev-parse", "other")+":"+sq)
}

// The PR makes a file g holding a line twice, removes one copy, then deletes g; main adds that line to
// f, the PR's merge of main drops it, and the PR then renames f to g. If the old g's removal or its
// deletion stood for the new g, nothing would print.
func TestDroppedCheckOwnCutEarlierFileAtTheName(t *testing.T) {
	r := droppedStart(t)
	r.on("pr")
	r.commit("an old g", "g", "main-added\nmain-added\n")
	r.commit("the old g loses a copy", "g", "main-added\n")
	r.git("rm", "-q", "g")
	r.commit("delete the old g")
	r.on("main")
	r.conflict()
	m := r.resolve("main", "f", droppedF("three-pr", "three-main"))
	r.git("mv", "f", "g")
	r.commit("rename f to g")
	r.expect("the line f lost, renamed to the name of a file the PR deleted: it prints",
		[]string{droppedSeven(m) + " f: main-added"}, 1, "main", "pr")
}

// main and the PR start with a line once, main adds a second copy, the PR adds a copy of its own and
// removes it again, and the PR's merge of main drops main's new copy. If a removal from a parent holding
// a copy the merge base also holds counted, the PR's own duplicate would stand for main's.
func TestDroppedCheckOwnCutOwnDuplicate(t *testing.T) {
	const line = "a line main and the PR start with once"
	r := droppedNewRepo(t)
	one := droppedAfter(line, "two")
	r.commit("one copy", "f", one)
	r.git("branch", "pr")
	r.commit("main's second copy", "f", droppedWith(one, "seven", line))
	r.on("pr")
	r.commit("pr's own copy", "f", droppedWith(one, "ten", line))
	r.commit("pr removes it again", "f", strings.Replace(one, "\neleven\n", "\neleven-pr\n", 1))
	m := r.resolve("main", "f", strings.Replace(one, "\neleven\n", "\neleven-pr\n", 1))
	r.expect("the merge drops main's new copy: it prints", []string{droppedSeven(m) + " f: " + line}, 1, "main", "pr")
}
