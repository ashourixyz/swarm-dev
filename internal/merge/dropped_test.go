package merge

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// The dropped-lines check on real repos, each built as tests/dropped_lines_test.sh builds the same
// shape, with the lines and exit code that file expects of the Python.

// droppedBase0 is the shell test's BASE0: f's lines on main before a case changes them.
var droppedBase0 = []string{"one", "two", "three", "four", "five", "six", "seven", "eight", "-- nine", "ten", "=======", "}", "eleven"}

// droppedStory is the PR's own story file in the --own cases.
const droppedStory = "board/stories/s.md"

// droppedF is f with BASE0's line three replaced by three (the shell test's lines).
func droppedF(three ...string) string {
	return strings.Join(slices.Concat([]string{"one", "two"}, three, droppedBase0[3:]), "\n") + "\n"
}

// droppedStart is the shell test's new_repo: f holds BASE0 on main, branch pr starts there, and main
// is checked out.
func droppedStart(t *testing.T) *droppedRepo {
	t.Helper()
	r := droppedNewRepo(t)
	r.commit("f", "f", strings.Join(droppedBase0, "\n")+"\n")
	r.git("branch", "pr")
	return r
}

// on checks out branch.
func (r *droppedRepo) on(branch string) {
	r.t.Helper()
	r.git("checkout", "-q", branch)
}

// conflict is the shell test's conflict: main replaces three with three-main and main-added, pr with
// three-pr; it leaves pr checked out.
func (r *droppedRepo) conflict() {
	r.t.Helper()
	r.commit("main's three", "f", droppedF("three-main", "main-added"))
	r.on("pr")
	r.commit("pr's three", "f", droppedF("three-pr"))
}

// start begins a merge of branch into the branch checked out, with no commit; a conflict leaves
// the merge for the case to resolve.
func (r *droppedRepo) start(branch string) {
	r.t.Helper()
	got, err := git.Repo{}.Run(iface.GitCall{Dir: r.dir, Bound: droppedSetupBound,
		Args: []string{"merge", "-q", "--no-ff", "--no-commit", branch}})
	if err != nil || got.TimedOut {
		r.t.Fatalf("git merge %s: %v %+v", branch, err, got)
	}
}

// finish commits the merge with every change in the work tree, and gives it.
func (r *droppedRepo) finish() string {
	r.t.Helper()
	r.git("add", "-A")
	r.git("commit", "-q", "--no-edit")
	return r.git("rev-parse", "HEAD")
}

// resolve merges branch into the branch checked out with each file (name, then content) resolved
// to its content, git's own merge for the rest, and gives the merge.
func (r *droppedRepo) resolve(branch string, files ...string) string {
	r.t.Helper()
	r.start(branch)
	for i := 0; i+1 < len(files); i += 2 {
		if err := os.WriteFile(filepath.Join(r.dir, files[i]), []byte(files[i+1]), 0o644); err != nil {
			r.t.Fatal(err)
		}
	}
	return r.finish()
}

// squash squash-merges branch into main, as main merges a PR.
func (r *droppedRepo) squash(branch string) string {
	r.t.Helper()
	r.on("main")
	r.git("merge", "-q", "--squash", branch)
	r.git("commit", "-q", "-m", "the parent (#1)")
	return r.git("rev-parse", "HEAD")
}

// octopus merges b1 and b2 into pr, each of the three adding a file of its own first, so the merge
// has three parents; it gives the merge.
func (r *droppedRepo) octopus() string {
	r.t.Helper()
	r.git("branch", "b1", "main")
	r.git("branch", "b2", "main")
	r.on("b1")
	r.commit("g", "g", "g1\n")
	r.on("b2")
	r.commit("h", "h", "h1\n")
	r.on("pr")
	r.commit("p", "p", "p1\n")
	r.git("merge", "-q", "--no-edit", "b1", "b2")
	return r.git("rev-parse", "HEAD")
}

// droppedOutput is what the check printed, then `exit <code>` on a line of its own, as the shell
// test's scan shows it; a run that errs ends the test.
func droppedOutput(t *testing.T, repo iface.Repo, args ...string) string {
	t.Helper()
	got, err := Dropped(DroppedDeps{Repo: repo}, args)
	if err != nil {
		t.Fatalf("Dropped(%q): %v", args, err)
	}
	return strings.Join(append(slices.Clone(got.Lines), "exit "+strconv.Itoa(got.Code)), "\n")
}

// expect runs the check over r with args after r's folder as a subtest named name, and fails it
// unless it prints want, each line, then exit code.
func (r *droppedRepo) expect(name string, want []string, code int, args ...string) {
	r.t.Helper()
	r.t.Run(name, func(t *testing.T) {
		t.Helper()
		wanted := strings.Join(append(slices.Clone(want), "exit "+strconv.Itoa(code)), "\n")
		if got := droppedOutput(t, git.Repo{}, append([]string{r.dir}, args...)...); got != wanted {
			t.Errorf("got:\n%s\nwant:\n%s", got, wanted)
		}
	})
}

// droppedSeven is a commit's first seven characters, as a line names it.
func droppedSeven(sha string) string { return sha[:droppedShortChars] }

// droppedStackedStop is sides' stop for a merge with neither parent on main.
func droppedStackedStop(m string) string {
	return "merge " + droppedSeven(m) + " is unchecked: neither parent is on main, so it is not a merge of main" +
		" (a stacked build's merge of its parent branch?)"
}

// If the merges were not listed, or a merge SHA given were not kept, or one given in capitals were
// not lowered, one of these would print another line or none.
func TestDroppedCheckTwoMerges(t *testing.T) {
	r := droppedStart(t)
	r.conflict()
	m1 := r.resolve("main", "f", droppedF("three-pr", "three-main"))
	r.on("main")
	r.commit("g", "g", "g1\n")
	r.on("pr")
	m2 := r.resolve("main")
	line := droppedSeven(m1) + " f: main-added"
	r.expect("the older of two merges dropped a base line", []string{line}, 1, "main", "pr")
	r.expect("with SHAs given, a merge not among them is not scanned", nil, 0, "main", "pr", m2)
	r.expect("a merge among the SHAs given, in capitals, is scanned", []string{line}, 1,
		"main", "pr", strings.ToUpper(m1), m2)
}

// If a side's file were read only under the merge's name for it, main's f would not be found as g.
func TestDroppedCheckRenamed(t *testing.T) {
	r := droppedStart(t)
	r.commit("main's three", "f", droppedF("three-main", "main-added"))
	r.on("pr")
	r.git("mv", "f", "g")
	r.commit("pr's three", "g", droppedF("three-pr"))
	m := r.resolve("main", "g", droppedF("three-pr"))
	r.expect("a file the PR renamed: the dropped base lines print under its new name",
		[]string{droppedSeven(m) + " g: three-main", droppedSeven(m) + " g: main-added"}, 1, "main", "pr")
}

// If a merge sides cannot check did not stop the check, the octopus would pass as clean.
func TestDroppedCheckOctopus(t *testing.T) {
	r := droppedStart(t)
	m := r.octopus()
	r.expect("an octopus merge stops naming it",
		[]string{"merge " + droppedSeven(m) + " has 3 parents: an octopus merge is not remerged, so it is not checked"}, 2, "main", "pr")
}

// If a merge were scanned as soon as its sides are read, the older merge's remerge diff would be
// read before the octopus stops the check.
func TestDroppedCheckStopBeforeAnyScan(t *testing.T) {
	r := droppedStart(t)
	r.conflict()
	r.resolve("main", "f", droppedF("three-pr", "three-main"))
	m := r.octopus()
	rec := &droppedRecorder{}
	want := "merge " + droppedSeven(m) + " has 3 parents: an octopus merge is not remerged, so it is not checked\nexit 2"
	if got := droppedOutput(t, rec, r.dir, "main", "pr"); got != want {
		t.Errorf("a drop before an octopus: got:\n%s\nwant:\n%s", got, want)
	}
	for _, call := range rec.calls {
		if slices.Contains(call.Args, "--remerge-diff") {
			t.Errorf("a drop before an octopus: the check read a remerge diff before every merge's sides: git %q", call.Args)
		}
	}
}

// If --merged were not read, or not lowered, the merge of the merged parent's branch would stop as
// unchecked; if it were taken for any merge, the merge with no --merged would pass.
func TestDroppedCheckMergedParent(t *testing.T) {
	r := droppedStart(t)
	r.on("pr")
	r.commit("pr's three", "f", droppedF("three-pr"))
	r.git("checkout", "-q", "-b", "child", "pr")
	r.commit("c", "c", "c1\n")
	r.on("pr")
	r.commit("pr's ten", "f", strings.Replace(droppedF("three-pr"), "\nten\n", "\nten-pr\n", 1))
	r.on("child")
	m := r.resolve("pr")
	sq := r.squash("pr")
	r.on("child")
	r.resolve("main")
	pair := strings.ToUpper(r.git("rev-parse", "pr") + ":" + sq)
	r.expect("a merge of a merged parent's branch, its second parent --merged in capitals: nothing", nil, 0,
		"main", "child", "--merged", pair)
	r.expect("the same merge with no --merged: unchecked", []string{droppedStackedStop(m)}, 2, "main", "child")
}

// If the first parent's part of a conflict were not read for a merge of a merged parent's branch,
// or a copy the build's own commits added were taken as the base's, this merge would pass or print.
// child's last commit keeps its file from being main's, which would leave nothing to drop.
func TestDroppedCheckMergedParentOwnCopy(t *testing.T) {
	r := droppedStart(t)
	r.on("pr")
	r.commit("pr's three", "f", droppedF("three-pr"))
	r.git("checkout", "-q", "-b", "child", "pr")
	r.commit("c", "c", "c1\n")
	r.on("main")
	r.commit("main's line", "f", strings.Join(droppedBase0, "\n")+"\nmain-added\n")
	r.on("child")
	r.resolve("main")
	tail := strings.Join(droppedBase0[10:], "\n") + "\nmain-added\n"
	upToNine := strings.Join(slices.Concat([]string{"one", "two", "three-pr"}, droppedBase0[3:9]), "\n") + "\n"
	r.commit("child's brace", "f", upToNine+"}\n"+tail)
	r.on("pr")
	r.commit("pr's ten", "f", strings.Replace(droppedF("three-pr"), "\nten\n", "\nten-pr\n", 1))
	r.on("child")
	m := r.resolve("pr", "f", upToNine+"ten-pr\n"+tail)
	sq := r.squash("pr")
	r.on("child")
	r.resolve("main")
	r.commit("child's own line", "f", r.git("show", "HEAD:f")+"\nchild-added\n")
	r.expect("a merge of a merged parent's branch dropping a } child added from child's part of a conflict: unchecked",
		[]string{"merge " + droppedSeven(m) + " is unchecked: f: }, dropped from its first parent's part of a conflict, has" +
			" copies the build's own commits added, so a count cannot tell whose copy it dropped"}, 2,
		"main", "child", "--merged", r.git("rev-parse", "pr")+":"+sq)
}

// If the head's own copies were not read, the line put back would still print.
func TestDroppedCheckPutBack(t *testing.T) {
	r := droppedStart(t)
	r.conflict()
	r.resolve("main", "f", droppedF("three-pr", "three-main"))
	r.commit("put it back", "f", droppedF("three-pr", "three-main", "main-added"))
	r.expect("a line the merge dropped and a later PR commit put back: nothing", nil, 0, "main", "pr")
}

// droppedAfter is BASE0 with line after each line named in at.
func droppedAfter(line string, at ...string) string {
	var out []string
	for _, l := range droppedBase0 {
		out = append(out, l)
		if slices.Contains(at, l) {
			out = append(out, line)
		}
	}
	return strings.Join(out, "\n") + "\n"
}

// A merge whose PR side held two copies of a line main added once, which git's merge keeps three times
// outside any conflict, and whose resolution dropped them all: the merge owes the PR side's two.
// If untouched were not read, the head that put the file back as main has it would print main-added
// once, short of those two; if it read main's tip alone, so would the same head once main moved on;
// if it cleared a file that is not main's, the head that never put the line back would not print.
func TestDroppedCheckRestored(t *testing.T) {
	const line = "main-added"
	mainF := droppedAfter(line, "two")
	start := func(t *testing.T) (*droppedRepo, string) {
		t.Helper()
		r := droppedStart(t)
		r.commit("main's line", "f", mainF)
		r.on("pr")
		r.commit("pr's two copies", "f", droppedAfter(line, "seven", "ten"))
		return r, r.resolve("main", "f", droppedAfter(line))
	}
	t.Run("put back as main has it", func(t *testing.T) {
		r, _ := start(t)
		r.commit("put main's file back", "f", mainF)
		r.expect("the head's file is main's: nothing", nil, 0, "main", "pr")
	})
	t.Run("put back, then main moved on", func(t *testing.T) {
		r, _ := start(t)
		r.commit("put main's file back", "f", mainF)
		r.on("main")
		r.commit("main's ten", "f", strings.Replace(mainF, "\nten\n", "\nten-main\n", 1))
		r.on("pr")
		r.expect("the head's file is main's at the merge base: nothing", nil, 0, "main", "pr")
	})
	t.Run("never put back", func(t *testing.T) {
		r, m := start(t)
		dropped := droppedSeven(m) + " f: " + line
		r.expect("the head still lacks main's line: it prints for each copy owed", []string{dropped, dropped}, 1, "main", "pr")
	})
}

// If a head line that extends a dropped one did not clear it, the row would print.
func TestDroppedCheckExtendedRow(t *testing.T) {
	const row = "flow prints cost then features"
	r := droppedStart(t)
	r.commit("main's row", "f", droppedF("three-main", row))
	r.on("pr")
	r.commit("pr's three", "f", droppedF("three-pr"))
	r.resolve("main", "f", droppedF("three-pr", "three-main", "flow prints cost then panes then features"))
	r.expect("a base line the resolution kept with words inserted: nothing", nil, 0, "main", "pr")
}

// If an own edit whose made line is empty were read as no edit (an empty line taken for no match),
// the line the PR's own commit blanked would print here; the Python prints nothing.
func TestDroppedCheckOwnEditToBlank(t *testing.T) {
	const line = "alpha beta gamma"
	r := droppedNewRepo(t)
	r.commit("A", "f", "anchor\n")
	r.git("branch", "pr")
	r.commit("B", "f", "anchor\n"+line+"\n")
	r.on("pr")
	r.commit("C", "f", "anchor\n"+line+"\n")
	r.commit("D", "f", "anchor\n\n")
	r.resolve("main", "f", "anchor\n\n")
	r.expect("a line both sides added that the PR's own commit blanked, the blank line kept: nothing", nil, 0, "main", "pr")
}

// If gone did not read the base, a line main's squash took off would print for the parent's merge
// still in a stacked child's history.
func TestDroppedCheckGoneFromBase(t *testing.T) {
	r := droppedStart(t)
	r.conflict()
	r.resolve("main", "f", droppedF("three-pr", "three-main"))
	r.git("checkout", "-q", "-b", "child", "pr")
	r.commit("c", "c", "c1\n")
	r.squash("pr")
	r.on("child")
	r.expect("a parent's merge dropped a line main's squash took off: nothing", nil, 0, "main", "child")
}

// If --own skipped its file whatever the head holds, the kept story file's line would not print;
// if it skipped nothing, the deleted one's would.
func TestDroppedCheckOwn(t *testing.T) {
	t.Run("kept", func(t *testing.T) {
		r := droppedStart(t)
		r.commit("story", droppedStory, "status: ready\nx\n")
		r.git("branch", "-f", "pr", "main")
		r.commit("fix", droppedStory, "status: ready\nfix: true\nx\n")
		r.on("pr")
		r.commit("review", droppedStory, "status: review\nx\n")
		m := r.resolve("main", droppedStory, "status: review\nx\n")
		r.expect("own story file kept by the head, a base line of it dropped: it prints with --own",
			[]string{droppedSeven(m) + " " + droppedStory + ": fix: true"}, 1, "main", "pr", "--own", droppedStory)
	})
	t.Run("deleted", func(t *testing.T) {
		r := droppedStart(t)
		r.commit("story", droppedStory, "status: ready\nx\n")
		r.git("branch", "-f", "pr", "main")
		r.commit("fix", droppedStory, "status: ready\nfix: true\nx\n")
		r.on("pr")
		r.commit("the story's work", "g", "g1\n") // the merge deletes the story, as an own commit's deletion clears it
		r.start("main")
		if err := os.Remove(filepath.Join(r.dir, droppedStory)); err != nil {
			t.Fatal(err)
		}
		m := r.finish()
		r.expect("own story file deleted by the head: no line of it prints with --own", nil, 0,
			"main", "pr", "--own", droppedStory)
		r.expect("the same with no --own: the line prints",
			[]string{droppedSeven(m) + " " + droppedStory + ": fix: true"}, 1, "main", "pr")
	})
}

// If the blank check took off more than ASCII whitespace, the no-break space line would not print;
// if it took off nothing, the spaces would.
func TestDroppedCheckBlank(t *testing.T) {
	r := droppedStart(t)
	r.commit("main's three", "f", droppedF("three-main", "   ", "\u00a0"))
	r.on("pr")
	r.commit("pr's three", "f", droppedF("three-pr"))
	m := r.resolve("main", "f", droppedF("three-pr", "three-main"))
	r.expect("a dropped line of spaces does not print; one of a no-break space does",
		[]string{droppedSeven(m) + " f: \u00a0"}, 1, "main", "pr")
}

// If git's failure to list the merges did not stop the check, it would pass with nothing scanned.
func TestDroppedCheckUnreadableRange(t *testing.T) {
	r := droppedStart(t)
	r.expect("a range git cannot read stops with git's line",
		[]string{"cannot list the merges in main..nope: fatal: bad revision 'main..nope'"}, 2, "main", "nope")
	r.expect("an argument that is not UTF-8 prints each such byte as ?, and git's line as droppedClean reads it",
		[]string{"cannot list the merges in ma?in..no?pe: fatal: bad revision 'ma\ufffdin?..no\ufffdpe'"}, 2,
		"ma\xffin\x01", "no\xffpe")
}

// If the arguments were read in any other way, these would not stop with the usage line before any
// git call. The line is spelled out, not taken from droppedUsage, so a change to its text goes red.
func TestDroppedCheckUsage(t *testing.T) {
	const usage = "usage: swarm.sh _dropped-lines <repo-dir> <base> <head> [--own <path>] [--merged <sha>:<squash>]... [--pr <PR URL>] [<merge sha>...]"
	for _, c := range []struct {
		name string
		args []string
	}{
		{"no arguments", nil},
		{"two arguments", []string{"repo", "main"}},
		{"a --merged with nothing after it", []string{"repo", "main", "pr", "--merged"}},
		{"a --merged with no colon", []string{"repo", "main", "pr", "--merged", "abc"}},
		{"a --merged with no squash", []string{"repo", "main", "pr", "--merged", "abc:"}},
		{"a --merged of three parts", []string{"repo", "main", "pr", "--merged", "abc:def:0"}},
		{"an --own with nothing after it", []string{"repo", "main", "pr", "--own"}},
		{"an --own with an empty path", []string{"repo", "main", "pr", "--own", ""}},
		{"a --pr with nothing after it", []string{"repo", "main", "pr", "--pr"}},
		{"a --pr that is a flag", []string{"repo", "main", "pr", "--pr", "--repo"}},
		{"a --pr of another host", []string{"repo", "main", "pr", "--pr", "https://example.com/o/r/pull/7"}},
		{"a --pr with words after its URL", []string{"repo", "main", "pr", "--pr", "https://github.com/o/r/pull/7 x"}},
		{"a --pr naming an issue", []string{"repo", "main", "pr", "--pr", "https://github.com/o/r/issues/7"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			rec := &droppedRecorder{}
			if got, want := droppedOutput(t, rec, c.args...), usage+"\nexit 2"; got != want {
				t.Errorf("args %q: got:\n%s\nwant:\n%s", c.args, got, want)
			}
			if len(rec.calls) > 0 {
				t.Errorf("args %q: git ran %q before the usage stop", c.args, rec.calls[0].Args)
			}
		})
	}
}

// If an argument the Python cannot encode were read on, the check would give lines or a stop where
// the Python raises.
func TestDroppedCheckNotUTF8(t *testing.T) {
	r := droppedStart(t)
	r.conflict()
	r.resolve("main", "f", droppedF("three-pr", "three-main"))
	t.Run("an --own path", func(t *testing.T) {
		if got, err := Dropped(DroppedDeps{Repo: git.Repo{}}, []string{r.dir, "main", "pr", "--own", "s\xff"}); err == nil {
			t.Errorf("an --own path that is not UTF-8: got %+v, want an error", got)
		}
	})
	// macOS refuses a loose ref with such a name, so it goes in packed-refs.
	ref := r.git("rev-parse", "main") + " refs/heads/ma\xffin\n"
	if err := os.WriteFile(filepath.Join(r.dir, ".git", "packed-refs"), []byte(ref), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Run("a base a file is read at", func(t *testing.T) {
		if got, err := Dropped(DroppedDeps{Repo: git.Repo{}}, []string{r.dir, "ma\xffin", "pr"}); err == nil {
			t.Errorf("a base that is not UTF-8, which a file is read at: got %+v, want an error", got)
		}
	})
}

// droppedG is a second file, g, with four lines, for the cases where a file goes.
const droppedG = "alpha one\nbeta two\ngamma three\ndelta four\n"

// TestDroppedCheckGoneFile is the check on a file one side no longer has. If gone read a base with
// no such file as still having its lines, "base deleted" would print main-added. If the head's
// missing file did not cap the merge's debt at the base's own changes, "PR deletes, base changed"
// would print every line of g and "PR deletes, base unchanged" would print all four. If gone took
// any missing file as gone, "base deleted another file" would print nothing.
func TestDroppedCheckGoneFile(t *testing.T) {
	t.Run("base deleted", func(t *testing.T) {
		r := droppedStart(t)
		r.conflict()
		r.resolve("main", "f", droppedF("three-pr", "three-main"))
		r.on("main")
		r.git("rm", "-q", "f")
		r.git("commit", "-q", "-m", "delete f")
		r.on("pr")
		r.expect("a dropped line of a file main has since deleted: nothing", nil, 0, "main", "pr")
	})
	t.Run("base deleted another file", func(t *testing.T) {
		r := droppedStart(t)
		r.commit("g", "g", droppedG)
		r.git("branch", "-f", "pr", "main")
		r.conflict()
		m := r.resolve("main", "f", droppedF("three-pr", "three-main"))
		r.on("main")
		r.git("rm", "-q", "g")
		r.git("commit", "-q", "-m", "delete g")
		r.on("pr")
		r.expect("a dropped line of f, which main keeps, after main deletes g: it prints",
			[]string{droppedSeven(m) + " f: main-added"}, 1, "main", "pr")
	})
	t.Run("PR deletes, base changed", func(t *testing.T) {
		r := droppedStart(t)
		r.commit("g", "g", droppedG)
		r.git("branch", "-f", "pr", "main")
		r.commit("main's g", "g", "alpha one\nbeta two main\ngamma three\ndelta four\nepsilon five main\n")
		r.on("pr")
		r.commit("pr's g", "g", "alpha one\nbeta two pr\ngamma three\ndelta four\n")
		r.start("main")
		if err := os.Remove(filepath.Join(r.dir, "g")); err != nil {
			t.Fatal(err)
		}
		m := r.finish()
		r.expect("the merge deletes g, which main changed: only main's changed lines print",
			[]string{droppedSeven(m) + " g: beta two main", droppedSeven(m) + " g: epsilon five main"}, 1, "main", "pr")
	})
	t.Run("PR deletes, base unchanged", func(t *testing.T) {
		r := droppedStart(t)
		r.commit("g", "g", droppedG)
		r.git("branch", "-f", "pr", "main")
		r.commit("main's f", "f", strings.Join(droppedBase0, "\n")+"\nmain-added\n")
		r.on("pr")
		r.commit("pr's h", "h", "h1\n")
		r.start("main")
		if err := os.Remove(filepath.Join(r.dir, "g")); err != nil {
			t.Fatal(err)
		}
		r.finish()
		r.expect("the merge deletes g, which main never changed: nothing", nil, 0, "main", "pr")
	})
}

// droppedTwinF is f.txt in the twin cases: first, then lines 2 to 9, with a fi after the 3 and after
// each line at names by its number.
func droppedTwinF(first string, at ...string) string {
	var b strings.Builder
	for i, line := range []string{first, "2", "3", "4", "5", "6", "7", "8", "9"} {
		b.WriteString(line + "\n")
		if n := strconv.Itoa(i + 1); n == "3" || slices.Contains(at, n) {
			b.WriteString("fi\n")
		}
	}
	return b.String()
}

// droppedTwinMove is file, the lines of f.txt, with a fi moved from after the line from to after the
// line to.
func droppedTwinMove(file, from, to string) string {
	lines := strings.Split(strings.TrimSuffix(file, "\n"), "\n")
	at := slices.Index(lines, from) + 1
	if at == 0 || at >= len(lines) || lines[at] != "fi" {
		panic("no fi after " + from)
	}
	lines = slices.Delete(lines, at, at+1)
	lines = slices.Insert(lines, slices.Index(lines, to)+1, "fi")
	return strings.Join(lines, "\n") + "\n"
}

// droppedTwinPlan is what a twin case changes in droppedTwinBuild's shape.
type droppedTwinPlan struct {
	late      bool // p1 adds only par.txt, and par adds its fi after it
	undo      bool // par takes its fi out again before the squash
	moved     bool // par moves its fi to after f.txt's 7 before the squash
	more      bool // par adds another fi after f.txt's 2 after p1, so its squash adds both
	again     bool // kid merges a second commit of par's branch, which changes par.txt
	againFi   bool // with again, that commit also adds a fi after f.txt's 2, which par takes out before the squash
	kidFi     bool // kid adds a fi of its own after f.txt's 5
	kidMoves  bool // kid moves par's fi to after f.txt's 5
	other     bool // kid merges a commit of a second parent's branch, bar, which then adds a fi after f.txt's 7
	shared    bool // a second PR, baz, cut from p1, adds a fi after f.txt's 7 and squash-merges after par
	mainFi    bool // main's commit after the squash adds a fi after f.txt's 6
	mainMoves bool // main's commit after the squash moves par's fi to after f.txt's 7
}

// droppedTwinShape is droppedTwinBuild's repo: p1, the commit of par's branch that kid merged first; sq,
// par's squash; before, sq's parent; pairs, a --merged pair for each commit of a parent's branch that
// kid merged and that parent's squash, as bash's merged_parent gives them; m, kid's merge of main, which
// kid's head is.
type droppedTwinShape struct {
	r                 *droppedRepo
	pairs             []string
	p1, sq, before, m string
}

// droppedTwinBuild is a stacked build's PR after its parent's squash, as gh-limit-handover's case has
// it. main has f.txt with one fi. par, cut there, adds a fi at f.txt's end, after the 9 (p1). kid, cut
// there too, changes f.txt's first line, merges p1, then changes the 9 to kid9 and adds kid10 after
// par's fi. main changes g.txt, squash-merges par (sq) and changes h.txt. kid merges main, keeping its
// own f.txt, and so drops main's part of the conflict at the 9, which holds par's fi (m). So the commit
// that adds par's fi is on kid's side of m, and the squash that adds it on main's, neither on the merge
// base of the two, and each side keeps the fi where that commit put it. p changes the shape.
func droppedTwinBuild(t *testing.T, p droppedTwinPlan) droppedTwinShape {
	t.Helper()
	r := droppedNewRepo(t)
	r.commit("A", "f.txt", droppedTwinF("1"))
	r.git("checkout", "-q", "-b", "par")
	p1 := ""
	if p.late {
		p1 = r.commit("P1", "par.txt", "par\n")
		r.commit("P2", "f.txt", droppedTwinF("1", "9"))
	} else {
		p1 = r.commit("P1", "f.txt", droppedTwinF("1", "9"))
	}
	switch {
	case p.undo:
		r.commit("P2", "f.txt", droppedTwinF("1"), "par.txt", "par\n")
	case p.moved:
		r.commit("P2", "f.txt", droppedTwinF("1", "7"))
	case p.more:
		r.commit("P2", "f.txt", droppedTwinF("1", "2", "9"))
	}
	b1 := ""
	if p.other {
		r.git("checkout", "-q", "-b", "bar", "main")
		b1 = r.commit("B1", "bar.txt", "bar\n")
		r.commit("B2", "f.txt", droppedTwinF("1", "7"))
	}
	if p.shared {
		r.git("checkout", "-q", "-b", "baz", p1)
		r.commit("Z1", "f.txt", droppedTwinF("1", "7", "9"))
	}
	r.git("checkout", "-q", "-b", "kid", "main")
	kidAt := []string{}
	if p.kidFi {
		kidAt = append(kidAt, "5")
	}
	r.commit("K1", "f.txt", droppedTwinF("kid", kidAt...))
	r.merge(p1)
	branches := []string{p1}
	if p.again {
		r.on("par")
		files := []string{"par.txt", "par again\n"}
		if p.againFi {
			files = append(files, "f.txt", droppedTwinF("1", "2", "9"))
		}
		branches = append(branches, r.commit("P2", files...))
		if p.againFi {
			r.commit("P3", "f.txt", droppedTwinF("1", "9"))
		}
		r.on("kid")
		r.merge(branches[1])
	}
	if p.other {
		r.merge(b1)
	}
	kidF := strings.Replace(r.git("show", "HEAD:f.txt")+"\n", "\n9\n", "\nkid9\n", 1) + "kid10\n"
	if p.kidMoves {
		kidF = droppedTwinMove(kidF, "kid9", "5")
	}
	r.commit("K2", "f.txt", kidF)
	r.on("main")
	before := r.commit("A2", "g.txt", "g\n")
	sq := r.squash("par")
	var pairs []string
	for _, b := range branches {
		pairs = append(pairs, b+":"+sq)
	}
	if p.other {
		pairs = append(pairs, b1+":"+r.squash("bar"))
	}
	if p.shared { // gh lists both PRs for p1, since baz's branch holds it
		pairs = append(pairs, p1+":"+r.squash("baz"))
	}
	mainF := r.git("show", "HEAD:f.txt") + "\n"
	switch {
	case p.mainFi:
		r.commit("M2", "f.txt", strings.Replace(mainF, "\n6\n", "\n6\nfi\n", 1))
	case p.mainMoves:
		r.commit("M2", "f.txt", droppedTwinMove(mainF, "9", "7"))
	default:
		r.commit("M2", "h.txt", "h\n")
	}
	r.on("kid")
	m := r.resolve("main", "f.txt", kidF)
	return droppedTwinShape{r: r, pairs: pairs, p1: p1, sq: sq, before: before, m: m}
}

// args is the check's command line over kid against main, with the shape's --merged pairs.
func (sh droppedTwinShape) args() []string {
	args := []string{sh.r.dir, "main", "kid"}
	for _, pair := range sh.pairs {
		args = append(args, "--merged", pair)
	}
	return args
}

// If the check counted a line twice where a stacked build's side holds its parent's commit that added
// it and the base side holds that parent's squash, as it did on gh-limit-handover (#1276), kid's merge
// of main would print par's fi, which it keeps from kid's side of the conflict.
func TestDroppedCheckTwinPasses(t *testing.T) {
	sh := droppedTwinBuild(t, droppedTwinPlan{})
	sh.r.expect("par's fi on both sides, through p1 and its squash: nothing", nil, 0, sh.args()[1:]...)
	sh = droppedTwinBuild(t, droppedTwinPlan{again: true})
	sh.r.expect("the same, kid merging two commits of par's branch: nothing", nil, 0, sh.args()[1:]...)
}

// If the twin count read only the --merged pairs, and not the pair droppedStack found for kid's merge
// of p1 through the PR's Merge after line, kid's merge of main would print par's fi. This is #2156's
// shape (grants-money-hold, held on 2026-12-15 on a } of cmd/swarm/grants.go): a base with par's
// squash, and a branch that merged par's branch and later the base, here with gh listing no merged PR
// for p1. Where main adds a fi of its own, the merge still drops it, and prints it.
func TestDroppedCheckTwinStacked(t *testing.T) {
	for _, tc := range []struct {
		name string
		plan droppedTwinPlan
		want int // the fi lines it prints
	}{
		{"par's fi on both sides, the squash found through Merge after: nothing", droppedTwinPlan{}, 0},
		{"the same, kid merging two commits of par's branch: nothing", droppedTwinPlan{again: true}, 0},
		{"main adds its own: it prints", droppedTwinPlan{mainFi: true}, 1},
	} {
		sh := droppedTwinBuild(t, tc.plan)
		host := &droppedStackGh{answers: map[string]iface.GhResult{
			"pr view " + droppedStackPR + " --json body": droppedStackOut(`{"body":` + droppedStackQuote(droppedStackBody) + `}`),
			"pr view " + droppedStackParentURL + " --json state,mergeCommit": droppedStackOut(
				`{"state":"MERGED","mergeCommit":{"oid":"` + sh.sq + `"}}`),
		}}
		got, err := Dropped(DroppedDeps{Repo: git.Repo{}, Host: host, Parents: droppedStackParents},
			[]string{sh.r.dir, "main", "kid", "--pr", droppedStackPR})
		if err != nil {
			t.Fatalf("%s: Dropped: %v", tc.name, err)
		}
		want := slices.Repeat([]string{droppedSeven(sh.m) + " f.txt: fi"}, tc.want)
		if !slices.Equal(got.Lines, want) || got.Code != min(tc.want, 1) {
			t.Errorf("%s: got %q, exit %d; want %q, exit %d", tc.name, got.Lines, got.Code, want, min(tc.want, 1))
		}
	}
}

// The real drops nearest the twin: kid's merge of main keeps kid's f.txt, and so drops a fi of main's
// own each time, and prints a line for each fi of main's that it took out. Each passes where the twin
// count is widened one way. "main adds its own" passes where a merge with a twin owes only the PR side's
// copies. "par adds another fi after the commit kid merged" and "par moves its fi" pass where a twin
// counts whatever change its squash made to the file, and "main moves par's fi after the squash" and
// "kid moves par's fi" where a side may have moved the twin's added lines since. "kid holds the commit
// before it" and "two parents, each adding a fi on one side only" pass where none of those is checked
// and the twin's change need not add the line; "the squash lacks it" and "kid merges par twice, the
// second adding a fi the squash lacks" pass there too where twice counts the branch commit's copies.
// "kid merges par twice" passes where it sums the twins' copies, and "two squashes hold the commit kid
// merged" where it sums them with none of the checks.
func TestDroppedCheckTwinRealDrops(t *testing.T) {
	for _, tc := range []struct {
		name  string
		plan  droppedTwinPlan
		lines int // the lines it prints, each the same
	}{
		{"main adds its own", droppedTwinPlan{mainFi: true}, 1},
		{"par adds another fi after the commit kid merged", droppedTwinPlan{more: true, kidFi: true}, 2},
		{"par moves its fi", droppedTwinPlan{moved: true}, 1},
		{"main moves par's fi after the squash", droppedTwinPlan{mainMoves: true}, 1},
		{"kid moves par's fi", droppedTwinPlan{kidMoves: true}, 1},
		{"the squash lacks it", droppedTwinPlan{undo: true, mainFi: true}, 1},
		{"kid holds the commit before it", droppedTwinPlan{late: true, kidFi: true}, 1},
		{"kid merges par twice", droppedTwinPlan{again: true, kidFi: true, mainFi: true}, 1},
		{"kid merges par twice, the second adding a fi the squash lacks", droppedTwinPlan{again: true, againFi: true, mainFi: true}, 1},
		{"two parents, each adding a fi on one side only", droppedTwinPlan{undo: true, other: true}, 1},
		{"two squashes hold the commit kid merged", droppedTwinPlan{shared: true, kidFi: true}, 1},
	} {
		sh := droppedTwinBuild(t, tc.plan)
		want := slices.Repeat([]string{droppedSeven(sh.m) + " f.txt: fi"}, tc.lines)
		sh.r.expect(tc.name, want, 1, sh.args()[1:]...)
	}
}

// If a twin's hunks counted where their context stands twice in the file, this would pass: par adds a
// fi in the first of two regions with the same lines, kid merges that commit, and par moves the fi to
// the second region before its squash, so the two hunks read the same. kid's merge of main keeps kid's
// f.txt and drops the squash's fi.
func TestDroppedCheckTwinRepeatedContext(t *testing.T) {
	region, withFi := "p\nq\nr\ns\nt\nu\n", "p\nq\nr\nfi\ns\nt\nu\n"
	file := func(one, two string) string { return "fi\none\n" + one + "two\n" + two + "end\n" }
	kidTwo := strings.Replace(region, "r\n", "kid-r\n", 1)
	r := droppedNewRepo(t)
	r.commit("A", "f.txt", file(region, region))
	r.git("checkout", "-q", "-b", "par")
	p1 := r.commit("P1", "f.txt", file(withFi, region))
	r.commit("P2", "f.txt", file(region, withFi))
	r.git("checkout", "-q", "-b", "kid", "main")
	r.commit("K1", "f.txt", file(region, kidTwo))
	r.merge(p1)
	sq := r.squash("par")
	r.commit("M2", "h.txt", "h\n")
	r.on("kid")
	m := r.resolve("main", "f.txt", file(withFi, kidTwo))
	r.expect("par moves its fi to a region with the same context: it prints", []string{droppedSeven(m) + " f.txt: fi"}, 1,
		"main", "kid", "--merged", p1+":"+sq)
}

// If a twin counted where its added line stood between the same two lines somewhere on each side, this
// would pass: par adds a fi between x and y in the first of two places that have them, kid merges that
// commit, and main moves the fi to the second place after par's squash. kid's merge of main keeps kid's
// f.txt and drops the moved fi.
func TestDroppedCheckTwinLikeNeighbours(t *testing.T) {
	file := func(one, two bool) string {
		at := map[bool]string{false: "x\ny\n", true: "x\nfi\ny\n"}
		return "fi\na\nb\n" + at[one] + "c\nd\ne\nf\n" + at[two] + "g\nh\n"
	}
	r := droppedNewRepo(t)
	r.commit("A", "f.txt", file(false, false))
	r.git("checkout", "-q", "-b", "par")
	p1 := r.commit("P1", "f.txt", file(true, false))
	r.git("checkout", "-q", "-b", "kid", "main")
	r.commit("K1", "k.txt", "k\n")
	r.merge(p1)
	sq := r.squash("par")
	r.commit("M2", "f.txt", file(false, true))
	r.on("kid")
	m := r.resolve("main", "f.txt", file(true, false))
	r.expect("main moves par's fi to a place between the same two lines: it prints", []string{droppedSeven(m) + " f.txt: fi"}, 1,
		"main", "kid", "--merged", p1+":"+sq)
}

// If droppedHunkAt took a line of the file that reads as an @@ line for one git wrote, as it did by
// reading the line's fields before its first character, the fi here would be at line 1000.
func TestDroppedAdded(t *testing.T) {
	hunks := []string{"@@ -1,3 +1,4 @@", " a", " @@ -1 +1000 @@", "+fi", " b"}
	if got := droppedAdded(hunks, []byte("fi")); !slices.Equal(got, []int{3}) {
		t.Errorf("droppedAdded = %v, want [3]", got)
	}
	if _, _, ok := droppedHunkAt(hunks[2], '+'); ok {
		t.Errorf("droppedHunkAt(%q) read a line of the file as an @@ line", hunks[2])
	}
}

// droppedShell is sh, a file of three functions, with each line of in standing after `  two words here`
// in the second; del leaves the second out, and tail ends the file.
func droppedShell(del bool, in, tail string) string {
	second := "second() {\n  local first second third\n  two words here\n" + in + "  three more words here\n  return the second answer\n}\n"
	if del {
		second = ""
	}
	return "first() {\n  a line of the first\n}\n" + second + "third() {\n  a line of the third\n}\n" + tail
}

// droppedOwnDelete is a repo whose sh main and pr start with, with pr's own commit deleting the second
// function, pr checked out.
func droppedOwnDelete(t *testing.T) *droppedRepo {
	t.Helper()
	r := droppedNewRepo(t)
	r.commit("sh", "sh", droppedShell(false, "", ""))
	r.git("checkout", "-q", "-b", "pr")
	r.commit("pr deletes the second function", "sh", droppedShell(true, "", ""))
	return r
}

// mainSh commits sh on main, and leaves pr checked out.
func (r *droppedRepo) mainSh(sh string) {
	r.t.Helper()
	r.on("main")
	r.commit("main's sh", "sh", sh)
	r.on("pr")
}

const droppedInside = "  main adds this line\n"

// The PR's own commit deleted a file that main then added lines to, and the merge kept the deletion. If a
// deleted file did not count as deleted code, main's lines would print; the last one, past the file's last
// line, also would if the rule for a file's ends held there. If the deletion counted once a later commit
// made the file again, or where the merge and no commit deleted it, nothing would print for those. If a
// deletion counted only by its lines, main's lines in a file that was empty would print.
func TestDroppedCheckOwnDeleteFile(t *testing.T) {
	const mainG = "alpha one\nbeta two\nmain's own line\ngamma three\ndelta four\nepsilon five main\n"
	build := func(t *testing.T, own bool) (*droppedRepo, string) {
		t.Helper()
		r := droppedNewRepo(t)
		r.commit("g", "g", droppedG)
		r.git("checkout", "-q", "-b", "pr")
		if own {
			r.git("rm", "-q", "g")
		}
		r.commit("pr's work", "h", "h1\n")
		r.on("main")
		r.commit("main's g", "g", mainG)
		r.on("pr")
		r.start("main")
		r.git("rm", "-q", "-f", "g")
		return r, r.finish()
	}
	r, m := build(t, true)
	r.expect("a file the PR's own commit deleted, main's lines in it: nothing", nil, 0, "main", "pr")
	want := []string{droppedSeven(m) + " g: main's own line", droppedSeven(m) + " g: epsilon five main"}
	r.commit("pr makes g again", "g", droppedG)
	r.expect("the same file made again by a later commit, without main's lines: they print", want, 1, "main", "pr")
	r, m = build(t, false)
	want = []string{droppedSeven(m) + " g: main's own line", droppedSeven(m) + " g: epsilon five main"}
	r.expect("a file only the merge deleted: main's lines print", want, 1, "main", "pr")
	r = droppedNewRepo(t)
	r.commit("an empty g", "g", "")
	r.git("checkout", "-q", "-b", "pr")
	r.git("rm", "-q", "g")
	r.commit("pr deletes it", "h", "h1\n")
	r.on("main")
	r.commit("main's g", "g", mainG)
	r.on("pr")
	r.start("main")
	r.git("rm", "-q", "-f", "g")
	r.finish()
	r.expect("an empty file the PR's own commit deleted, main's lines in it: nothing", nil, 0, "main", "pr")
}

// The PR's own commit deleted a function, main edited inside it, and the merge kept the deletion. If a
// line the base added inside deleted code did not clear, it would print.
func TestDroppedCheckOwnDeleteFunction(t *testing.T) {
	r := droppedOwnDelete(t)
	r.mainSh(droppedShell(false, droppedInside, ""))
	r.resolve("main", "sh", droppedShell(true, "", ""))
	r.expect("a line main added inside a function the PR's own commit deleted: nothing", nil, 0, "main", "pr")
}

// main adds a line beside the code the PR's own commit deleted. If a line by code the PR kept
// counted as inside it, the first would not print; if the 3 lines each way were not all read, the second
// would not; if a line past the file's last line counted as inside it, the last would not.
func TestDroppedCheckOwnDeleteBeside(t *testing.T) {
	t.Run("before code the PR kept", func(t *testing.T) {
		r := droppedOwnDelete(t)
		r.mainSh(strings.Replace(droppedShell(false, "", ""), "third() {", "# main's note on the third\nthird() {", 1))
		m := r.resolve("main", "sh", droppedShell(true, "", ""))
		r.expect("a line main added between the deleted function and the next: it prints",
			[]string{droppedSeven(m) + " sh: # main's note on the third"}, 1, "main", "pr")
	})
	t.Run("in the deleted code, by code the PR kept", func(t *testing.T) {
		r := droppedOwnDelete(t)
		r.mainSh(strings.Replace(droppedShell(false, "", ""), "second() {\n", "second() {\n"+droppedInside, 1))
		m := r.resolve("main", "sh", droppedShell(true, "", ""))
		r.expect("a line main added at the top of the deleted function, with a kept line in its context: it prints",
			[]string{droppedSeven(m) + " sh:   main adds this line"}, 1, "main", "pr")
	})
	t.Run("at the file's end", func(t *testing.T) {
		const last = "last() {\n  a line of the last\n  another line of it\n  a third line here\n  a fourth line here\n  and a fifth one\n}\n"
		r := droppedNewRepo(t)
		r.commit("sh", "sh", droppedShell(false, "", last))
		r.git("checkout", "-q", "-b", "pr")
		r.commit("pr deletes the last function", "sh", droppedShell(false, "", ""))
		r.mainSh(droppedShell(false, "", last+"main_new() { true; }\n"))
		m := r.resolve("main", "sh", droppedShell(false, "", ""))
		r.expect("a function main added after the deleted last one: it prints",
			[]string{droppedSeven(m) + " sh: main_new() { true; }"}, 1, "main", "pr")
	})
}

// The deletion was undone: by a commit before the merge, which then dropped main's whole function, or by
// one after it, which put back the function without main's line. If the commits after the deletion
// were not read, no line of main's would print, for these or for a file main deleted and then made again.
func TestDroppedCheckOwnDeletePutBack(t *testing.T) {
	dropped := func(m string) string { return droppedSeven(m) + " sh: " + strings.TrimSuffix(droppedInside, "\n") }
	t.Run("before the merge", func(t *testing.T) {
		r := droppedOwnDelete(t)
		r.commit("pr puts it back", "sh", droppedShell(false, "", ""))
		r.mainSh(droppedShell(false, droppedInside, ""))
		m := r.resolve("main", "sh", droppedShell(true, "", ""))
		if got := droppedOutput(t, git.Repo{}, r.dir, "main", "pr"); !strings.Contains(got, dropped(m)) {
			t.Errorf("a deletion undone before the merge: got:\n%s\nwant a line %q", got, dropped(m))
		}
	})
	t.Run("by the merge", func(t *testing.T) {
		r := droppedOwnDelete(t)
		r.mainSh(droppedShell(false, droppedInside, ""))
		m := r.resolve("main", "sh", droppedShell(false, "", ""))
		r.commit("pr deletes it again", "sh", droppedShell(true, "", ""))
		r.expect("a merge that kept main's function without main's line: it prints", []string{dropped(m)}, 1, "main", "pr")
	})
	t.Run("before the merge, then deleted by a merge", func(t *testing.T) {
		r := droppedNewRepo(t)
		r.commit("g", "g", droppedG)
		r.git("checkout", "-q", "-b", "pr")
		r.git("rm", "-q", "g")
		r.commit("pr deletes g", "h", "h1\n")
		r.commit("pr puts it back", "g", droppedG)
		r.on("main")
		r.git("rm", "-q", "g")
		r.commit("main deletes g", "k", "k1\n")
		r.on("pr")
		r.resolve("main")
		r.on("main")
		r.commit("main makes g again", "g", droppedG+"epsilon five main\n")
		r.on("pr")
		r.start("main")
		r.git("rm", "-q", "-f", "g")
		m := r.finish()
		var want []string
		for _, line := range strings.Split(strings.TrimSpace(droppedG)+"\nepsilon five main", "\n") {
			want = append(want, droppedSeven(m)+" g: "+line)
		}
		r.expect("a file whose deletion was undone, then deleted by main and made again: main's lines print", want, 1, "main", "pr")
	})
	t.Run("after the merge", func(t *testing.T) {
		r := droppedOwnDelete(t)
		r.mainSh(droppedShell(false, droppedInside, ""))
		m := r.resolve("main", "sh", droppedShell(true, "", ""))
		r.commit("pr puts it back", "sh", droppedShell(false, "", ""))
		r.expect("a deletion undone after the merge, without main's line: it prints", []string{dropped(m)}, 1, "main", "pr")
		r.commit("pr deletes it again", "sh", droppedShell(true, "", ""))
		r.expect("the same, then made again after the merge: it prints", []string{dropped(m)}, 1, "main", "pr")
	})
}

// The PR's own commit moved the function to another file, or re-indented it, and the merge lost main's edit
// of it. If code the PR's diff adds elsewhere counted as deleted, nothing would print; nor would the last case
// if that were read only over a whole run of deleted lines, and not around main's edit.
func TestDroppedCheckOwnDeleteMoved(t *testing.T) {
	second := strings.TrimSuffix(strings.TrimPrefix(droppedShell(false, "", ""), "first() {\n  a line of the first\n}\n"),
		"third() {\n  a line of the third\n}\n")
	indented := strings.Replace(droppedShell(false, "", ""), second, "  "+strings.ReplaceAll(strings.TrimSuffix(second, "\n"), "\n", "\n  ")+"\n", 1)
	for _, tc := range []struct{ name, sh, lib string }{
		{"moved to another file", droppedShell(true, "", ""), second},
		{"re-indented where it stands", indented, "lib\n"},
	} {
		r := droppedNewRepo(t)
		r.commit("sh", "sh", droppedShell(false, "", ""))
		r.git("checkout", "-q", "-b", "pr")
		r.commit("pr's move", "sh", tc.sh, "lib", tc.lib)
		r.mainSh(droppedShell(false, droppedInside, ""))
		m := r.resolve("main", "sh", tc.sh)
		r.expect("a function the PR's own commit "+tc.name+", main's edit of it lost: it prints",
			[]string{droppedSeven(m) + " sh:   main adds this line"}, 1, "main", "pr")
	}
	first := "first() {\n  a line of the first\n}\n"
	r := droppedNewRepo(t)
	r.commit("sh", "sh", droppedShell(false, "", ""))
	r.git("checkout", "-q", "-b", "pr")
	third := strings.TrimPrefix(droppedShell(true, "", ""), first)
	r.commit("pr moves the first and deletes the second", "sh", third, "lib", first)
	r.mainSh(strings.Replace(droppedShell(false, "", ""), "of the first\n", "of the first\n"+droppedInside, 1))
	m := r.resolve("main", "sh", third)
	r.expect("a function moved by the commit that deleted the longer one after it, main's edit of it lost: it prints",
		[]string{droppedSeven(m) + " sh:   main adds this line"}, 1, "main", "pr")
}

// main adds the same line inside the deleted function and after the file's last line, in one merge or in
// two, and the merge drops both. If the deletion cleared every copy, or a later merge counted again the
// copy an earlier one cleared, nothing would print. Nor would the second case if the copy the child's own
// removal clears (droppedOwnCut's use) could be cleared again as a line of the deleted function.
func TestDroppedCheckOwnDeleteOneCopy(t *testing.T) {
	line := strings.TrimSuffix(droppedInside, "\n")
	t.Run("one merge", func(t *testing.T) {
		r := droppedOwnDelete(t)
		r.mainSh(droppedShell(false, droppedInside, droppedInside))
		m := r.resolve("main", "sh", droppedShell(true, "", ""))
		r.expect("main's line inside the deleted function and beside it: one prints", []string{droppedSeven(m) + " sh: " + line}, 1, "main", "pr")
	})
	t.Run("one cleared as the PR's own removal", func(t *testing.T) {
		r := droppedNewRepo(t)
		r.commit("sh", "sh", droppedShell(true, "", ""))
		r.git("checkout", "-q", "-b", "par")
		r.commit("the parent's two copies", "sh", droppedShell(false, droppedInside, droppedInside))
		r.git("checkout", "-q", "-b", "pr")
		r.commit("the child deletes the function", "sh", droppedShell(true, "", droppedInside))
		r.squash("par")
		r.on("pr")
		m := r.resolve("main", "sh", droppedShell(true, "", ""))
		r.expect("the copy the child kept, which its merge dropped: it prints", []string{droppedSeven(m) + " sh: " + line}, 1, "main", "pr")
	})
	t.Run("two merges", func(t *testing.T) {
		r := droppedOwnDelete(t)
		r.mainSh(droppedShell(false, droppedInside, ""))
		r.resolve("main", "sh", droppedShell(true, "", ""))
		r.mainSh(droppedShell(false, droppedInside, droppedInside))
		m := r.resolve("main", "sh", droppedShell(true, "", ""))
		r.expect("the copy beside it, which a second merge dropped: it prints", []string{droppedSeven(m) + " sh: " + line}, 1, "main", "pr")
	})
}

// A stacked build's own commit deletes part of a file its parent made, the parent's squash brings the file
// to main, and the build's merge of main keeps the deletion, as on #2363. The } has a copy in the merge
// base, so no count says which copy went. If a line of the deleted code that main's file has too did not
// count as inside the deletion, the } would print.
func TestDroppedCheckOwnDeleteParentsCode(t *testing.T) {
	r := droppedNewRepo(t)
	r.commit("sh", "sh", droppedShell(true, "", ""))
	r.git("checkout", "-q", "-b", "par")
	r.commit("the parent's second function", "sh", droppedShell(false, "", ""))
	r.git("checkout", "-q", "-b", "pr")
	r.commit("the child deletes it", "sh", droppedShell(true, "", ""), "c", "c1\n")
	r.squash("par")
	r.on("pr")
	r.resolve("main", "sh", droppedShell(true, "", "# the child's own note\n"))
	r.expect("the parent's function, which the child deleted and main's squash brought back: nothing", nil, 0, "main", "pr")
}

// A stacked build deletes a function its parent's branch keeps and edits beside, then merges that branch,
// keeping the deletion. If a commit on that branch, which does not come after the deletion, counted as
// putting the function back, main's line in it would print.
func TestDroppedCheckOwnDeleteParallelBranch(t *testing.T) {
	parent := func(sh string) string { return strings.Replace(sh, "a line of the third", "the parent's line", 1) }
	r := droppedOwnDelete(t)
	r.git("checkout", "-q", "-b", "par", "main")
	r.commit("the parent's third", "sh", parent(droppedShell(false, "", "")))
	r.on("pr")
	r.resolve("par", "sh", parent(droppedShell(true, "", "")))
	sq := r.squash("par")
	r.mainSh(parent(droppedShell(false, droppedInside, "")))
	r.resolve("main", "sh", parent(droppedShell(true, "", "")))
	r.expect("main's line in a function the build deleted, its parent's branch merged after: nothing", nil, 0,
		"main", "pr", "--merged", r.git("rev-parse", "par")+":"+sq)
}

// The PR deletes a file git takes as binary, and main makes it a shorter text file. git gives no hunks
// between the two, so if none were read as the same file, the check would panic on a line main's lacks.
func TestDroppedCheckOwnDeleteBinary(t *testing.T) {
	r := droppedNewRepo(t)
	r.commit("a binary g", "g", "a\x00b\ntwo\nthree\nfour\n")
	r.git("checkout", "-q", "-b", "pr")
	r.git("rm", "-q", "g")
	r.commit("pr deletes it", "h", "h1\n")
	r.on("main")
	r.commit("main's g is text", "g", "main's text\n")
	r.on("pr")
	r.start("main")
	r.git("rm", "-q", "-f", "g")
	m := r.finish()
	r.expect("a binary file the PR deleted, which main made text: its line prints",
		[]string{droppedSeven(m) + " g: main's text"}, 1, "main", "pr")
}
