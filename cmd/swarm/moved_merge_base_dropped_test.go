package main

import (
	"bytes"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// The _dropped-lines entry on real merges. Each case is a small history: f holds the same thirteen lines
// (movedMergeBaseLines) on main and on pr, each side commits, and pr merges main with the resolution the
// case gives. A base line that resolution dropped prints as `<merge sha7> f: <text>` with exit 1 until
// the head holds it again; the PR's own lines, edits and removals never print; a merge the check cannot
// read exits 2 with why. One git fast-import writes every history into one repo, each case's branches
// under a folder of its own. internal/merge's TestDroppedCheck tests hold more of the same check's shapes.

// movedMergeBaseLines is f before a case changes it. '=======' has a conflict marker's text, '-- nine'
// starts as a diff's header line does, and '}' stands for a line that is in many places.
var movedMergeBaseLines = []string{"one", "two", "three", "four", "five", "six", "seven", "eight", "-- nine", "ten", "=======", "}", "eleven"}

// movedMergeBaseF is f with each edit made: `<line>+<text>` adds text after the line, `<line>=<text>` puts
// text in its place and `<line>-` takes it out. Each edit names one of f's own lines, and text may hold
// line breaks.
func movedMergeBaseF(edits ...string) string {
	after, instead := map[string][]string{}, map[string]*string{}
	for _, e := range edits {
		at := strings.IndexAny(e, "+=-")
		if strings.HasPrefix(e, "-- nine") {
			at = len("-- nine")
		} else if strings.HasPrefix(e, "=======") {
			at = len("=======")
		}
		if at < 1 || !slices.Contains(movedMergeBaseLines, e[:at]) {
			panic("no line of f in the edit " + e)
		}
		line, text := e[:at], e[at+1:]
		switch e[at] {
		case '+':
			after[line] = append(after[line], text)
		case '=':
			instead[line] = &text
		default:
			instead[line] = nil
		}
	}
	var out []string
	for _, l := range movedMergeBaseLines {
		if text, ok := instead[l]; !ok {
			out = append(out, l)
		} else if text != nil {
			out = append(out, *text)
		}
		out = append(out, after[l]...)
	}
	return movedMergeBaseText(out...)
}

// movedMergeBaseText is lines, each ended with a newline.
func movedMergeBaseText(lines ...string) string { return strings.Join(lines, "\n") + "\n" }

// movedMergeBaseThree is f with three replaced by lines.
func movedMergeBaseThree(lines ...string) string {
	return movedMergeBaseF("three=" + strings.Join(lines, "\n"))
}

// movedMergeBaseGraph is the fast-import stream and what each branch holds as it is written. A commit is
// named by its mark, `:<n>`, and `:<n>:7` stands for its first seven characters; shas puts them in.
type movedMergeBaseGraph struct {
	stream bytes.Buffer
	marks  int
	dir    string // the case's folder of branches
	tips   map[string]string
	first  map[string]string // each commit's first parent
	files  map[string]map[string]string
	shas   map[string]string
}

func newMovedMergeBaseGraph() *movedMergeBaseGraph {
	return &movedMergeBaseGraph{shas: map[string]string{}, first: map[string]string{}}
}

// start begins a history in dir: main with f, and pr at it.
func (g *movedMergeBaseGraph) start() {
	g.tips, g.files = map[string]string{}, map[string]map[string]string{"main": {"f": movedMergeBaseF()}}
	g.write("main")
	g.cut("pr", "main")
}

// ref is a branch's name in the repo.
func (g *movedMergeBaseGraph) ref(branch string) string { return g.dir + "/" + branch }

// write is a commit on branch with parents and the branch's files as they now are.
func (g *movedMergeBaseGraph) write(branch string, parents ...string) string {
	g.marks++
	mark := ":" + strconv.Itoa(g.marks)
	_, _ = fmt.Fprintf(&g.stream, "commit refs/heads/%s\nmark %s\ncommitter t <t@t> %d +0000\ndata 1\nm\n", g.ref(branch), mark, 1700000000+g.marks)
	for i, p := range parents {
		if i == 0 {
			g.first[mark] = p
		}
		_, _ = fmt.Fprintf(&g.stream, "%s %s\n", []string{"from", "merge"}[min(i, 1)], p)
	}
	g.stream.WriteString("deleteall\n")
	for _, name := range slices.Sorted(maps.Keys(g.files[branch])) {
		body := g.files[branch][name]
		_, _ = fmt.Fprintf(&g.stream, "M 100644 inline %s\ndata %d\n%s\n", strconv.Quote(name), len(body), body)
	}
	g.tips[branch] = mark
	return mark
}

// up is the commit n first parents above branch's tip.
func (g *movedMergeBaseGraph) up(branch string, n int) string {
	at := g.tips[branch]
	for range n {
		at = g.first[at]
	}
	return at
}

// put sets branch's files, name then content; "" takes a file out.
func (g *movedMergeBaseGraph) put(branch string, files []string) {
	for i := 0; i < len(files); i += 2 {
		if g.files[branch][files[i]] = files[i+1]; files[i+1] == "" {
			delete(g.files[branch], files[i])
		}
	}
}

// commit is a commit on branch that changes files.
func (g *movedMergeBaseGraph) commit(branch string, files ...string) string {
	g.put(branch, files)
	return g.write(branch, g.tips[branch])
}

// cut makes branch at from.
func (g *movedMergeBaseGraph) cut(branch, from string) {
	g.tips[branch], g.files[branch] = g.tips[from], maps.Clone(g.files[from])
	_, _ = fmt.Fprintf(&g.stream, "reset refs/heads/%s\nfrom %s\n\n", g.ref(branch), g.tips[from])
}

// merge merges other into branch: the files branch lacks come from other, and files are the resolution.
func (g *movedMergeBaseGraph) merge(branch, other string, files ...string) string {
	for name, body := range g.files[other] {
		if _, ok := g.files[branch][name]; !ok {
			g.files[branch][name] = body
		}
	}
	g.put(branch, files)
	return g.write(branch, g.tips[branch], g.tips[other])
}

// squash is other's squash merge into main: main then holds other's files, and files over them.
func (g *movedMergeBaseGraph) squash(other string, files ...string) string {
	g.put("main", slices.Concat(g.pairs(other), files))
	return g.write("main", g.tips["main"])
}

// pairs is branch's files as put takes them.
func (g *movedMergeBaseGraph) pairs(branch string) []string {
	var out []string
	for name, body := range g.files[branch] {
		out = append(out, name, body)
	}
	return out
}

// both is one change made twice: a commit on pr, and main's squash of it.
func (g *movedMergeBaseGraph) both(f string) {
	g.commit("pr", "f", f)
	g.commit("main", "f", f)
}

// movedMergeBaseMark is a commit's name in a case's arguments and wants.
var movedMergeBaseMark = regexp.MustCompile(`:(\d+)(:7)?`)

// fill puts the commits' SHAs in the place of their marks in s.
func (g *movedMergeBaseGraph) fill(s string) string {
	return movedMergeBaseMark.ReplaceAllStringFunc(s, func(m string) string {
		mark, short := strings.CutSuffix(m, ":7")
		if sha, ok := g.shas[mark]; ok && short {
			return sha[:7]
		} else if ok {
			return sha
		}
		return m
	})
}

// movedMergeBaseScan is one run of the check over a case's repo: its base and head branches, the arguments
// after them, and the lines and exit it wants.
type movedMergeBaseScan struct {
	name       string
	base, head string
	args       []string
	lines      []string
	code       int
}

// movedMergeBaseClean is a scan of pr against main that prints nothing; movedMergeBaseDrops one that
// prints a line of f for each text, dropped by merge.
func movedMergeBaseClean(name string) movedMergeBaseScan {
	return movedMergeBaseScan{name: name, base: "main", head: "pr"}
}

func movedMergeBaseDrops(name, merge string, texts ...string) movedMergeBaseScan {
	s := movedMergeBaseScan{name: name, base: "main", head: "pr", code: 1}
	for _, text := range texts {
		s.lines = append(s.lines, merge+":7 f: "+text)
	}
	return s
}

// on is the scan with head in pr's place and args after it.
func (s movedMergeBaseScan) on(head string, args ...string) movedMergeBaseScan {
	s.head, s.args = head, args
	return s
}

// movedMergeBaseShape is one history and its scans.
type movedMergeBaseShape func(g *movedMergeBaseGraph) []movedMergeBaseScan

// movedMergeBaseImport writes every shape into one repo and gives it, the graph with its SHAs in, and each
// shape's scans, whose base and head are full branch names. An `at` branch a shape cut pins a head part way.
func movedMergeBaseImport(t *testing.T, shapes []movedMergeBaseShape) (string, *movedMergeBaseGraph, []movedMergeBaseScan) {
	t.Helper()
	g := newMovedMergeBaseGraph()
	var scans []movedMergeBaseScan
	for i, shape := range shapes {
		g.dir = "c" + strconv.Itoa(i)
		g.start()
		for _, s := range shape(g) {
			s.base, s.head = g.ref(s.base), g.ref(s.head)
			scans = append(scans, s)
		}
	}
	return g.load(t), g, scans
}

// load writes the graph into a new bare repo and gives it, and reads each commit's SHA into shas.
func (g *movedMergeBaseGraph) load(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "acme", "widget.git")
	refsGit(t, t.TempDir(), "init", "-q", "--bare", dir)
	marks := filepath.Join(dir, "marks")
	cmd := exec.Command("git", "fast-import", "--quiet", "--export-marks="+marks)
	cmd.Dir, cmd.Stdin = dir, &g.stream
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git fast-import: %v\n%s", err, out)
	}
	data, err := os.ReadFile(marks)
	if err != nil {
		t.Fatal(err)
	}
	for l := range strings.Lines(string(data)) {
		mark, sha, _ := strings.Cut(strings.TrimSpace(l), " ")
		g.shas[mark] = sha
	}
	return dir
}

// movedMergeBaseGitEnv is git with no user or system config for the test and what it starts, so a merge's
// remerge diff is git's default whatever the machine sets.
func movedMergeBaseGitEnv(t *testing.T) {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	for _, who := range []string{"AUTHOR", "COMMITTER"} {
		t.Setenv("GIT_"+who+"_NAME", "t")
		t.Setenv("GIT_"+who+"_EMAIL", "t@t")
	}
}

// TestMovedMergeBaseDroppedLines runs the _dropped-lines entry on every shape. A check that stops counting
// a line the way a shape's name says prints other lines, or exits otherwise, and turns that shape red.
func TestMovedMergeBaseDroppedLines(t *testing.T) {
	movedMergeBaseGitEnv(t)
	dir, g, scans := movedMergeBaseImport(t, slices.Concat(movedMergeBaseResolutions(), movedMergeBaseStacked(),
		movedMergeBaseRestored(), movedMergeBaseExtended(), movedMergeBaseBytes(), movedMergeBaseOwnEdits(),
		movedMergeBaseOwnCopies(), movedMergeBaseOwnUndone(), movedMergeBaseOwnMoved(), movedMergeBaseOwnKept(),
		movedMergeBaseOwnList(), movedMergeBaseOwnRun(), movedMergeBaseOwnLeft(), movedMergeBaseStoryFile()))
	for _, s := range scans {
		t.Run(s.name, func(t *testing.T) {
			t.Parallel()
			var out, errs bytes.Buffer
			args := []string{"_dropped-lines", dir, s.base, s.head}
			for _, a := range s.args {
				args = append(args, g.fill(a))
			}
			code := run(entries, args, &call{stdout: &out, stderr: &errs, store: store.Files{}})
			want := ""
			for _, l := range s.lines {
				want += g.fill(l) + "\n"
			}
			if code != s.code || out.String() != want || errs.String() != "" {
				t.Errorf("exit %d, stderr %q, printed:\n%swant exit %d:\n%s", code, errs.String(), out.String(), s.code, want)
			}
		})
	}
}

// movedMergeBaseResolutions are the plain resolutions: what is a base line, what is the PR's own, and how
// a line that is in f more than once is counted.
func movedMergeBaseResolutions() []movedMergeBaseShape {
	f, three := movedMergeBaseF, movedMergeBaseThree
	clean, drops := movedMergeBaseClean, movedMergeBaseDrops
	// conflict is main's three-main and main-added against pr's lines for three.
	conflict := func(g *movedMergeBaseGraph, prs ...string) {
		g.commit("main", "f", three("three-main", "main-added"))
		g.commit("pr", "f", three(prs...))
	}
	return []movedMergeBaseShape{
		func(g *movedMergeBaseGraph) []movedMergeBaseScan {
			g.commit("pr", "g", "g-pr\n")
			g.commit("main", "h", "h1\n")
			g.merge("pr", "main")
			g.cut("at", "pr")
			conflict(g, "three-pr")
			g.merge("pr", "main", "f", three("three-pr", "three-main", "main-added"))
			return []movedMergeBaseScan{clean("a clean merge: nothing").on("at"),
				clean("a conflict resolved by keeping both sides drops only its markers: nothing")}
		},
		func(g *movedMergeBaseGraph) []movedMergeBaseScan {
			conflict(g, "three-pr")
			m := g.merge("pr", "main", "f", f("three=three-pr\nthree-main\nmain-added", "=======-"))
			return []movedMergeBaseScan{drops("a dropped '=======' line prints once; the conflict marker of that text does not", m, "=======")}
		},
		func(g *movedMergeBaseGraph) []movedMergeBaseScan {
			conflict(g, "three-pr")
			g.merge("pr", "main", "f", three("three-main", "main-added"))
			return []movedMergeBaseScan{clean("the resolution dropped the PR's line, not the base's: nothing")}
		},
		func(g *movedMergeBaseGraph) []movedMergeBaseScan {
			g.commit("main", "f", f("five=five-main"))
			g.commit("pr", "f", f("four-"))
			g.merge("pr", "main", "f", f("four-", "five=five-main"))
			g.cut("at", "pr")
			g.commit("pr", "f", f("four-", "five=five-main", "seven-"))
			return []movedMergeBaseScan{clean("a line the PR removed before the merge, inside the conflict hunk: nothing").on("at"),
				clean("a line a PR commit removed after the merge: nothing")}
		},
		func(g *movedMergeBaseGraph) []movedMergeBaseScan {
			g.commit("main", "f", three("three-main", "   "))
			g.commit("pr", "f", three("three-pr"))
			m := g.merge("pr", "main", "f", f("three=three-pr\nthree-main", "-- nine-"))
			return []movedMergeBaseScan{drops("a whitespace-only line is not printed; a line both parents had is", m, "-- nine")}
		},
		func(g *movedMergeBaseGraph) []movedMergeBaseScan {
			conflict(g, "three-pr")
			g.cut("sw", "main")
			m := g.merge("sw", "pr", "f", three("three-main", "three-pr"))
			return []movedMergeBaseScan{drops("a merge whose parents are in swapped order: the same dropped line is found", m, "main-added").on("sw")}
		},
		func(g *movedMergeBaseGraph) []movedMergeBaseScan {
			conflict(g, "three-pr", "}")
			g.merge("pr", "main", "f", three("three-main", "main-added"))
			return []movedMergeBaseScan{clean("a PR-side conflict line whose text is elsewhere in the base file: nothing")}
		},
		func(g *movedMergeBaseGraph) []movedMergeBaseScan {
			prs := []string{"three-pr", "p1", "p2", "p3", "p4", "p5", "p6", "p7", "p8"}
			conflict(g, append(slices.Clone(prs), "}")...)
			g.merge("pr", "main", "f", three(append(prs, "three-main", "main-added")...))
			return []movedMergeBaseScan{clean("a PR-side '}' dropped in a conflict split over two hunks: nothing")}
		},
		func(g *movedMergeBaseGraph) []movedMergeBaseScan {
			g.commit("main", "one", "a\n")
			g.cut("pr", "main")
			g.commit("main", "one", "a-main\n")
			g.commit("pr", "f", three("three-pr"))
			m := g.merge("pr", "main", "one", "a-pr\n")
			s := drops("a one-line file the resolution rewrote, its hunk header with no counts: the base line prints", m)
			s.lines = []string{m + ":7 one: a-main"}
			return []movedMergeBaseScan{s}
		},
		// d has '}' twice, pr removed the second and main edited the line after it.
		func(g *movedMergeBaseGraph) []movedMergeBaseScan {
			g.commit("main", "d", "x\n}\ny\n}\nz\n")
			g.cut("pr", "main")
			g.commit("main", "d", "x\n}\ny\n}\nz-main\n")
			g.commit("pr", "d", "x\n}\ny\nz\n")
			g.merge("pr", "main", "d", "x\n}\ny\nz-main\n")
			return []movedMergeBaseScan{clean("a copy of a duplicated line that the PR removed, which the resolution follows: nothing")}
		},
		// pr removed d's one 'return nil', and main added a second in a hunk that conflicts. The head owes
		// main's two less the one pr removed.
		func(g *movedMergeBaseGraph) []movedMergeBaseScan {
			g.commit("main", "d", "a\nreturn nil\nb\nc\nd\ne\n")
			g.cut("pr", "main")
			g.commit("main", "d", "a\nreturn nil\nb\nc-main\nreturn nil\nd\ne\n")
			g.commit("pr", "d", "a\nb\nc-pr\nd\ne\n")
			m := g.merge("pr", "main", "d", "a\nb\nc-pr\nd\ne\n")
			g.cut("at", "pr")
			g.commit("pr", "d", "a\nb\nc-pr\nc-main\nreturn nil\nd\ne\n")
			s := drops("a base copy of a line the PR removed another copy of, which the resolution dropped, prints", m).on("at")
			s.lines = []string{m + ":7 d: c-main", m + ":7 d: return nil"}
			return []movedMergeBaseScan{s, clean("the same once a PR commit puts both back, one 'return nil' to main's two: nothing")}
		},
		func(g *movedMergeBaseGraph) []movedMergeBaseScan {
			g.commit("main", "d", "x\n}\ny\n}\nz\n")
			g.cut("pr", "main")
			g.commit("main", "d", "x\n}\ny\n}\nz-main\n")
			g.commit("pr", "d", "x\ny\n}\nz\n")
			m := g.merge("pr", "main", "d", "x\ny\nz-main\n")
			s := drops("the other copy of a duplicated line the PR removed one of, dropped by the resolution, prints", m)
			s.lines = []string{m + ":7 d: }"}
			return []movedMergeBaseScan{s}
		},
		// main's section adds a second '}', which the resolution drops, and it moves f's own '}' to the top.
		func(g *movedMergeBaseGraph) []movedMergeBaseScan {
			g.commit("main", "f", three("three-main", "}"))
			g.commit("pr", "f", three("three-pr"))
			m := g.merge("pr", "main", "f", "}\n"+f("three=three-pr\nthree-main", "}-"))
			return []movedMergeBaseScan{drops("two copies of a line removed and one added back, the file short of one: it prints once", m, "}")}
		},
		func(g *movedMergeBaseGraph) []movedMergeBaseScan {
			g.commit("main", "n", "n-main\n")
			g.commit("pr", "n", "n-pr\n")
			m := g.merge("pr", "main", "n", "n-pr\n")
			s := drops("a base line of a file the merge base lacks, which the resolution dropped, prints", m)
			s.lines = []string{m + ":7 n: n-main"}
			return []movedMergeBaseScan{s}
		},
		// Both sides add the line after two, then pr replaces three and moves its copy after seven.
		func(g *movedMergeBaseGraph) []movedMergeBaseScan {
			g.both(f("two+added-line"))
			g.commit("pr", "f", f("three=three-pr", "seven+added-line"))
			g.merge("pr", "main", "f", f("three=three-pr", "seven+added-line"))
			return []movedMergeBaseScan{clean("a line both sides added, new to the file (main's squash, the PR's own commit), kept once: nothing")}
		},
		func(g *movedMergeBaseGraph) []movedMergeBaseScan {
			g.commit("main", "f", f("two+added-line"))
			g.commit("pr", "f", f("seven+added-line"))
			g.merge("pr", "main", "f", f("seven+added-line"))
			return []movedMergeBaseScan{clean("a line both sides added in two places, which git's merge keeps twice, kept once: nothing")}
		},
		func(g *movedMergeBaseGraph) []movedMergeBaseScan {
			g.commit("main", "f", f("two+added-line"))
			g.commit("pr", "f", f("seven=seven-pr"))
			m := g.merge("pr", "main", "f", f("seven=seven-pr"))
			return []movedMergeBaseScan{drops("a line main added and the PR did not, dropped by the resolution, prints", m, "added-line")}
		},
		func(g *movedMergeBaseGraph) []movedMergeBaseScan {
			g.commit("main", "f", f("two+added-line", "five+added-line"))
			g.commit("pr", "f", f("seven+added-line"))
			m := g.merge("pr", "main", "f", f("seven+added-line"))
			return []movedMergeBaseScan{drops("a line main added twice and the PR once, kept once: it prints once", m, "added-line")}
		},
		// f has one '}' already, so the copy each side adds can be an addition of its own: the head owes three.
		func(g *movedMergeBaseGraph) []movedMergeBaseScan {
			g.commit("main", "f", f("two+}"))
			g.commit("pr", "f", f("seven+}"))
			m := g.merge("pr", "main", "f", f("seven+}"))
			g.cut("at", "pr")
			g.commit("pr", "f", f("two+}", "seven+}"))
			return []movedMergeBaseScan{drops("a line the merge base had, a copy each side added, main's dropped by the resolution: it prints", m, "}").on("at"),
				clean("the same once a PR commit puts main's '}' back, three in the head: nothing")}
		},
	}
}

// movedMergeBaseStacked are a stacked build's merges of its parent's branch, which --merged names with
// the parent's squash, and its merges of main after that squash.
func movedMergeBaseStacked() []movedMergeBaseShape {
	f, three := movedMergeBaseF, movedMergeBaseThree
	clean, drops := movedMergeBaseClean, movedMergeBaseDrops
	unread := func(name, line string, args ...string) movedMergeBaseScan {
		return movedMergeBaseScan{name: name, base: "main", head: "child", args: args, lines: []string{line}, code: 2}
	}
	threePr, tenPr := three("three-pr"), f("three=three-pr", "ten=ten-pr")
	// kid is child cut from pr after pr's three-pr, with a file of its own.
	kid := func(g *movedMergeBaseGraph) {
		g.commit("pr", "f", threePr)
		g.cut("child", "pr")
		g.commit("child", "c", "c1\n")
	}
	// parentMerged is child's merge of pr, resolved to resolution, then pr's squash and child's merge of it.
	parentMerged := func(g *movedMergeBaseGraph, resolution string) (m, sq string) {
		kid(g)
		g.commit("pr", "f", tenPr)
		m = g.merge("child", "pr", "f", resolution)
		sq = g.squash("pr")
		g.merge("child", "main")
		return m, sq
	}
	// aheadSquash is pr's squash, then a main line child merges, before child merges pr.
	aheadSquash := func(g *movedMergeBaseGraph) (sq string) {
		kid(g)
		g.commit("pr", "f", tenPr)
		sq = g.squash("pr")
		g.commit("main", "f", tenPr+"main-added\n")
		g.merge("child", "main", "f", tenPr+"main-added\n")
		return sq
	}
	// squashedParent is pr's merge dropping main-added on purpose, child stacked on it, and pr's squash.
	squashedParent := func(g *movedMergeBaseGraph) {
		g.commit("main", "f", three("three-main", "main-added"))
		g.commit("pr", "f", threePr)
		g.merge("pr", "main", "f", three("three-pr", "three-main"))
		g.cut("child", "pr")
		g.commit("child", "c", "c1\n")
		g.squash("pr")
	}
	return []movedMergeBaseShape{
		func(g *movedMergeBaseGraph) []movedMergeBaseScan {
			m, sq := parentMerged(g, tenPr)
			before, off := g.up("pr", 1), g.up("child", 2)
			return []movedMergeBaseScan{
				unread("a merge of a merged parent's branch, --merged naming another commit of that branch: unchecked",
					"merge "+m+":7 is unchecked: neither parent is on "+g.ref("main")+", so it is not a merge of "+g.ref("main")+
						" (a stacked build's merge of its parent branch?)", "--merged", before+":"+sq),
				unread("the same with --merged naming a squash that is not on main: unchecked, naming the squash",
					"merge "+m+":7 is unchecked: "+off+":7, the squash of its second parent's PR, is not on "+g.ref("main"),
					"--merged", g.tips["pr"]+":"+off)}
		},
		func(g *movedMergeBaseGraph) []movedMergeBaseScan {
			m, sq := parentMerged(g, f("three=three-pr", "ten=ten-pr", "six-"))
			return []movedMergeBaseScan{drops("a merge of a merged parent's branch that drops a line main and that branch still hold: it prints", m, "six").
				on("child", "--merged", g.tips["pr"]+":"+sq)}
		},
		// Two merged PRs can hold the merge's second parent: main's first commit, with no g, stands in for
		// the other's squash. Alone it leaves g unread, and a line counts when any of the squashes has it.
		func(g *movedMergeBaseGraph) []movedMergeBaseScan {
			first := g.tips["main"]
			g.commit("pr", "g", "g1\ng2\ng3\n")
			g.cut("child", "pr")
			g.commit("child", "g", "g1\ng2-kid\ng3\n")
			g.commit("pr", "g", "g1\ng2-pr\ng3\n")
			m := g.merge("child", "pr", "g", "g1\ng2-kid\ng3\n")
			sq, pr := g.squash("pr"), g.tips["pr"]
			s := drops("the same with a second --merged, the parent's own squash: the line it dropped prints", m).
				on("child", "--merged", pr+":"+first, "--merged", pr+":"+sq)
			s.lines = []string{m + ":7 g: g2-pr"}
			return []movedMergeBaseScan{s, unread("a merge of a parent's branch with --merged naming only a squash that lacks the file: unchecked",
				"merge "+m+":7 is unchecked: g, in a conflict, is not on its base side under that name or a rename git finds", "--merged", pr+":"+first)}
		},
		// child holds a commit of main that pr's branch lacks, and its merge of pr is git's own.
		func(g *movedMergeBaseGraph) []movedMergeBaseScan {
			kid(g)
			g.commit("main", "f", f("eleven+main-added"))
			g.merge("child", "main", "f", f("three=three-pr", "eleven+main-added"))
			g.commit("pr", "f", tenPr)
			g.merge("child", "pr", "f", f("three=three-pr", "ten=ten-pr", "eleven+main-added"))
			sq := g.squash("pr", "f", f("three=three-pr", "ten=ten-pr", "eleven+main-added"))
			g.merge("child", "main")
			return []movedMergeBaseScan{clean("a merge of a merged parent's branch, its first parent ahead on main, that is git's own merge: nothing").
				on("child", "--merged", g.tips["pr"]+":"+sq)}
		},
		// The same by hand: main's second '}' is on child's side alone, and child's merge of pr, which took
		// its own '}' out, drops that one too. main's third comes in later, so the head is still one short.
		func(g *movedMergeBaseGraph) []movedMergeBaseScan {
			kid(g)
			g.commit("main", "f", "}\n"+f())
			g.merge("child", "main", "f", "}\n"+threePr)
			g.commit("pr", "f", f("three=three-pr", "}-"))
			m := g.merge("child", "pr", "f", f("three=three-pr", "}-"))
			sq := g.squash("pr", "f", "}\n"+f("three=three-pr", "}-"))
			g.commit("main", "f", "}\n"+f("three=three-pr", "five+}", "}-"))
			g.merge("child", "main", "f", f("three=three-pr", "five+}", "}-"))
			return []movedMergeBaseScan{drops("a merge of a merged parent's branch, its first parent ahead on main, resolved by hand and dropping a line of main: it prints", m, "}").
				on("child", "--merged", g.tips["pr"]+":"+sq)}
		},
		func(g *movedMergeBaseGraph) []movedMergeBaseScan {
			sq := aheadSquash(g)
			m := g.merge("child", "pr", "f", tenPr)
			return []movedMergeBaseScan{drops("a merge of a merged parent's branch, the squash older than the main child holds, dropping main's newer line: it prints", m, "main-added").
				on("child", "--merged", g.tips["pr"]+":"+sq)}
		},
		func(g *movedMergeBaseGraph) []movedMergeBaseScan {
			sq := aheadSquash(g)
			m := g.merge("child", "pr", "f", "")
			return []movedMergeBaseScan{drops("a merge of a merged parent's branch that deletes f, the squash older than the main child holds: the base's changes print, main's newer line too", m, "ten-pr", "main-added").
				on("child", "--merged", g.tips["pr"]+":"+sq)}
		},
		// A line the base itself no longer has does not count: at main's tip, then at child's merge base too,
		// then only there.
		func(g *movedMergeBaseGraph) []movedMergeBaseScan {
			squashedParent(g)
			g.merge("child", "main")
			g.cut("then", "main")
			g.commit("main", "f", three("three-pr", "three-main")+"main-added\n")
			s := clean("a stacked child has merged main since the squash took off a line its parent's merge dropped: nothing").on("child")
			s.base = "then"
			return []movedMergeBaseScan{s, clean("the same once main has the line again, after child's merge of main: nothing").on("child")}
		},
		func(g *movedMergeBaseGraph) []movedMergeBaseScan {
			squashedParent(g)
			g.commit("main", "f", f("three=three-pr\nthree-main", "seven=seven-main\nseven-added"))
			g.commit("child", "f", f("three=three-pr\nthree-main", "seven=seven-child"))
			m := g.merge("child", "main", "f", f("three=three-pr\nthree-main", "seven=seven-child\nseven-main"))
			return []movedMergeBaseScan{drops("a stacked child's own merge drops a line main still has: it prints; its parent's merge prints nothing", m, "seven-added").on("child")}
		},
		// pr's merge drops the '}' main added and pr puts it back; main's third '}' is pr's own, through its
		// squash, so child does not owe it a second time.
		func(g *movedMergeBaseGraph) []movedMergeBaseScan {
			g.commit("main", "f", f("two+}"))
			g.commit("pr", "f", f("seven+}"))
			g.merge("pr", "main", "f", f("seven+}"))
			g.commit("pr", "f", f("two+}", "seven+}"))
			g.cut("child", "pr")
			g.commit("child", "c", "c1\n")
			g.squash("pr")
			g.merge("child", "main")
			return []movedMergeBaseScan{clean("a stacked child whose parent put its dropped line back, after the parent's squash and child's merge of main: nothing").on("child")}
		},
	}
}

// movedMergeBaseRestored are dropped lines a later commit put back, or did not.
func movedMergeBaseRestored() []movedMergeBaseShape {
	f, three := movedMergeBaseF, movedMergeBaseThree
	clean, drops := movedMergeBaseClean, movedMergeBaseDrops
	// dropped is pr's merge of main keeping three-pr and three-main, main having added lines after it.
	dropped := func(g *movedMergeBaseGraph, mains ...string) string {
		g.commit("main", "f", three(append([]string{"three-main"}, mains...)...))
		g.commit("pr", "f", three("three-pr"))
		return g.merge("pr", "main", "f", three("three-pr", "three-main"))
	}
	return []movedMergeBaseShape{
		func(g *movedMergeBaseGraph) []movedMergeBaseScan {
			m := dropped(g, "main-added")
			g.commit("pr", "f", f("three=three-pr\nthree-main", "ten=ten-pr"))
			return []movedMergeBaseScan{drops("a line the merge dropped that a later PR commit did not put back: it prints", m, "main-added")}
		},
		func(g *movedMergeBaseGraph) []movedMergeBaseScan {
			m := dropped(g, "main-added", "main-added")
			g.cut("at", "pr")
			g.commit("pr", "f", three("three-pr", "three-main", "main-added"))
			return []movedMergeBaseScan{drops("two copies of a line the merge dropped: both print", m, "main-added", "main-added").on("at"),
				drops("the same once a later PR commit puts one of the two back: it prints once", m, "main-added")}
		},
		// main adds the line again, which a clean merge brings in: it does not stand in for the dropped one.
		func(g *movedMergeBaseGraph) []movedMergeBaseScan {
			m := dropped(g, "main-added")
			g.commit("main", "f", f("three=three-main\nmain-added", "eleven+main-added"))
			g.merge("pr", "main", "f", f("three=three-pr\nthree-main", "eleven+main-added"))
			g.cut("at", "pr")
			g.commit("pr", "f", f("three=three-pr\nthree-main\nmain-added", "eleven+main-added"))
			return []movedMergeBaseScan{drops("a dropped line main added again since, brought in by a clean merge: the head holds one of two, it prints", m, "main-added").on("at"),
				clean("the same once a PR commit puts the dropped copy back: nothing")}
		},
		func(g *movedMergeBaseGraph) []movedMergeBaseScan {
			m := dropped(g, "main-added")
			g.commit("pr", "f", "", "g", three("three-pr", "three-main"))
			g.cut("at", "pr")
			g.commit("pr", "g", three("three-pr", "three-main", "main-added"))
			return []movedMergeBaseScan{drops("a dropped line of a file a later PR commit renamed, not put back: it prints under the merge's name", m, "main-added").on("at"),
				clean("the same once a PR commit puts it back in the renamed file: nothing")}
		},
		// Two merges drop the same line, and the one that owes the most counts: the newest copies print.
		func(g *movedMergeBaseGraph) []movedMergeBaseScan {
			m1 := dropped(g, "main-added", "main-added")
			g.commit("pr", "f", three("three-pr", "three-main", "main-added"))
			g.commit("main", "f", three("three-main-2", "main-added", "main-added"))
			m2 := g.merge("pr", "main", "f", three("three-pr", "three-main-2"))
			g.cut("at", "pr")
			g.commit("pr", "f", three("three-pr", "three-main-2", "main-added"))
			s := drops("two copies of a line, both dropped, one put back, then dropped by a second merge: it prints twice", m1, "main-added").on("at")
			s.lines = append(s.lines, m2+":7 f: main-added")
			return []movedMergeBaseScan{s, drops("the same once a PR commit puts one back: it prints once, under the newer merge", m2, "main-added")}
		},
	}
}

// movedMergeBaseExtend is a shape where main puts three-main and mains in three's place, and pr's merge
// keeps three-pr, three-main and kept.
func movedMergeBaseExtend(mains, kept []string, want func(m string) movedMergeBaseScan) movedMergeBaseShape {
	return func(g *movedMergeBaseGraph) []movedMergeBaseScan {
		g.commit("main", "f", movedMergeBaseThree(append([]string{"three-main"}, mains...)...))
		g.commit("pr", "f", movedMergeBaseThree("three-pr"))
		return []movedMergeBaseScan{want(g.merge("pr", "main", "f", movedMergeBaseThree(append([]string{"three-pr", "three-main"}, kept...)...)))}
	}
}

// movedMergeBaseExtended are base lines the resolution kept with words added, which are no drops, and the
// lines that look so but are.
func movedMergeBaseExtended() []movedMergeBaseShape {
	f := movedMergeBaseF
	clean, drops := movedMergeBaseClean, movedMergeBaseDrops
	const row, own = "flow prints cost then features", "local rc i"
	var shapes []movedMergeBaseShape
	for _, c := range []struct {
		name        string
		mains, kept []string
		drop        string
	}{
		{"a base line the resolution kept re-indented: nothing", []string{row}, []string{"    " + row}, ""},
		{"a base line the resolution kept with a word inserted and one taken out: it prints", []string{row}, []string{"flow prints cost then panes"}, row},
		{"a base line the resolution kept with a word inserted and one changed: it prints", []string{row}, []string{"flow prints cost then panes then feature"}, row},
		{"a base line the resolution kept with a word inserted and its words reordered: it prints", []string{row}, []string{"flow prints features then panes then cost"}, row},
		{"two base lines extended into one head line: the second prints", []string{"flow prints cost and features", "flow prints cost and panes"},
			[]string{"flow prints cost and features and panes"}, "flow prints cost and panes"},
		{"a dropped two-word line that an added three-word line holds: it prints", []string{"exit 1"}, []string{"|| exit 1"}, "exit 1"},
		{"a dropped three-word line that an added line of eleven words holds: it prints", []string{"echo failed >&2"},
			[]string{`[ -n "x" ] && echo failed >&2 || exit 1`}, "echo failed >&2"},
		{"a dropped line that a base line the resolution kept extends: it prints", []string{row, row + " and panes"}, []string{row + " and panes"}, row},
		{"a dropped line whose words a head line joins with U+00A0: that line does not extend it, and it prints", []string{row},
			[]string{strings.ReplaceAll(row, " ", "\u00a0")}, row},
		// The first dropped line takes the first of the two in the head file's order, though the other sorts before it.
		{"two spare head lines extend a dropped line: it takes the first in the head file's order, and the next dropped line prints",
			[]string{"flow prints cost", "flow prints panes"}, []string{"then flow prints cost panes", "flow prints cost and time"}, "flow prints panes"},
	} {
		shapes = append(shapes, movedMergeBaseExtend(c.mains, c.kept, func(m string) movedMergeBaseScan {
			if c.drop == "" {
				return clean(c.name)
			}
			return drops(c.name, m, c.drop)
		}))
	}
	return append(shapes,
		func(g *movedMergeBaseGraph) []movedMergeBaseScan {
			movedMergeBaseExtend([]string{row, row + " and panes"}, []string{row + " and panes"}, clean)(g)
			g.commit("main", "f", "")
			g.merge("pr", "main")
			return []movedMergeBaseScan{clean("a dropped line of a file main has since deleted, which pr's later merge of main keeps: nothing")}
		},
		// The head holds three, one more than main and one short of the four it owes: a spare copy of the
		// dropped line's own text never stands for it.
		func(g *movedMergeBaseGraph) []movedMergeBaseScan {
			g.commit("main", "f", f("two+"+own))
			g.cut("pr", "main")
			g.commit("main", "f", f("two+"+own, "two+"+own))
			prs := f("two+"+own, "seven+"+own, "seven+"+own)
			g.commit("pr", "f", prs)
			return []movedMergeBaseScan{drops("a dropped line the head holds more copies of than the base, short of what it owes: it prints", g.merge("pr", "main", "f", prs), own)}
		})
}

// movedMergeBaseBytes are the bytes a dropped line and its file's name print as.
func movedMergeBaseBytes() []movedMergeBaseShape {
	drops := movedMergeBaseDrops
	long := strings.Repeat("a", 299) + "é"
	var shapes []movedMergeBaseShape
	for _, c := range []struct{ name, file, line, shown string }{
		{"a dropped line holding bytes 01 and 7f: it prints with both taken off", "f", "a\x01b\x7fc", "f: abc"},
		{"a dropped line of 310 characters: it prints cut to 300 characters, not bytes, one é kept whole", "f", long + "ébbbbbbbbb", "f: " + long},
		{"a dropped line of bytes e2 82 then A: it prints one U+FFFD then A", "f", "\xe2\x82A", "f: \ufffdA"},
		{"a dropped line of bytes ff fe then A: it prints two U+FFFD then A", "f", "\xff\xfeA", "f: \ufffd\ufffdA"},
		{"a dropped line of bytes ed a0 80 (a surrogate) then A: it prints three U+FFFD then A", "f", "\xed\xa0\x80A", "f: \ufffd\ufffd\ufffdA"},
		{"a dropped line of a file whose name git quotes (a double quote and a tab): the name prints unquoted", "q\"t\tx", "main-added", "q\"tx: main-added"},
		{"a dropped line of a file whose name holds a space: the name prints with no trailing tab", "a b.md", "main-added", "a b.md: main-added"},
		{"a dropped line of a file whose name holds é: the name prints as is", "é.md", "main-added", "é.md: main-added"},
		{"a dropped line of only U+00A0: it is not blank, and prints", "f", "\u00a0", "f: \u00a0"},
	} {
		shapes = append(shapes, func(g *movedMergeBaseGraph) []movedMergeBaseScan {
			if c.file != "f" {
				g.commit("main", c.file, movedMergeBaseF())
				g.cut("pr", "main")
			}
			g.commit("main", c.file, movedMergeBaseThree("three-main", c.line))
			g.commit("pr", c.file, movedMergeBaseThree("three-pr"))
			m := g.merge("pr", "main", c.file, movedMergeBaseThree("three-pr", "three-main"))
			s := drops(c.name, m)
			s.lines = []string{m + ":7 " + c.shown}
			return []movedMergeBaseScan{s}
		})
	}
	return append(shapes, func(g *movedMergeBaseGraph) []movedMergeBaseScan {
		g.commit("main", "f", movedMergeBaseThree("three-main")+"last-main") // no newline ends it
		g.commit("pr", "f", movedMergeBaseThree("three-pr"))
		m := g.merge("pr", "main", "f", movedMergeBaseThree("three-pr", "three-main"))
		return []movedMergeBaseScan{drops("a dropped last line with no newline at the end of the file: it prints", m, "last-main")}
	})
}

// The lines the PR's own edits are made on in the shapes below.
const (
	movedMergeBaseWorded   = "the helper reads the file"
	movedMergeBaseReworded = "the binary reads the file"
	movedMergeBaseThird    = "the binary reads one file"
)

// movedMergeBaseEdits is a shape: when both is set, pr and main each make it; pr then commits each of prs,
// and merges main as kept. After the merge pr commits each of later. The scan prints one line of f, drop,
// or nothing when it is "".
func movedMergeBaseEdits(name, drop, both string, prs []string, kept string, later ...string) movedMergeBaseShape {
	return func(g *movedMergeBaseGraph) []movedMergeBaseScan {
		g.both(both)
		for _, f := range prs {
			g.commit("pr", "f", f)
		}
		m := g.merge("pr", "main", "f", kept)
		for _, f := range later {
			g.commit("pr", "f", f)
		}
		if drop == "" {
			return []movedMergeBaseScan{movedMergeBaseClean(name)}
		}
		return []movedMergeBaseScan{movedMergeBaseDrops(name, m, drop)}
	}
}

// movedMergeBaseOwnEdits: a line the PR's own commit edited is no drop, and one a merge alone dropped is.
// Both sides add worded after two, or twice, unless a shape says otherwise.
func movedMergeBaseOwnEdits() []movedMergeBaseShape {
	const w, r = movedMergeBaseWorded, movedMergeBaseReworded
	f, edits, drops := movedMergeBaseF, movedMergeBaseEdits, movedMergeBaseDrops
	twice, one := f("two+"+w, "five+"+w), f("two+"+r, "five+"+w)
	split := "two+" + r + "\nthe binary reads the files"
	extra := "two+" + w + " extra\n" + r
	return []movedMergeBaseShape{
		edits("a line both sides added that the PR's own commit reworded, the reword kept: nothing", "", f("two+"+w), []string{f("two+" + r)}, f("two+"+r)),
		// One edit stands for one dropped copy, however many lines it made or however often it was made.
		edits("two copies both sides added, one reworded by the PR's own commit and one by the merge alone: one prints", w, twice, []string{one}, f("two+"+r, "five+"+r)),
		edits("two copies the PR's own commit reworded, one put back, the merge keeping it and the other reword: nothing", "", twice,
			[]string{f("two+"+r, "five+"+r), f("two+"+w, "five+"+r)}, f("two+"+w, "five+"+r)),
		edits("a copy the PR's own commit made two lines of, and one the merge alone deleted: one prints", w, twice, []string{f(split, "five+"+w)}, f(split)),
		edits("a copy the PR's own commit made an extension and a reword of, and one the merge alone deleted: one prints", w, twice, []string{f(extra, "five+"+w)}, f(extra)),
		edits("a copy the PR's own commit made an extension and a reword of, the merge extending it further, and one the merge alone deleted: one prints", w, twice,
			[]string{f(extra, "five+"+w)}, f("two+"+w+" extra tail\n"+r)),
		edits("a copy the PR's own commits split, put back and split again, and one the merge alone deleted: one prints", w, twice,
			[]string{f(split, "five+"+w), twice, f(split, "five+"+w)}, f(split)),
		edits("a copy the PR's own commits split and then deleted, the other copy split, the merge dropping both of main's: one prints", w, f("two+"+w, "four+"+w),
			[]string{f(split, "four+"+w), f("four+" + w), f("four+" + movedMergeBaseThird + "\nthe binary reads two files")},
			f("four+"+movedMergeBaseThird+"\nthe binary reads two files")),
		edits("a copy the PR's own commits reworded, put back and reworded again, and one the merge alone reworded: one prints", w, twice,
			[]string{one, twice, one}, f("two+"+r, "five+"+r)),
		// An edit made after the merge stands for none of the merge's dropped lines.
		func(g *movedMergeBaseGraph) []movedMergeBaseScan {
			g.commit("main", "f", twice)
			g.commit("pr", "f", f("seven+"+r))
			m := g.merge("pr", "main", "f", f("two+"+w, "seven+"+r))
			g.commit("pr", "f", f("two+"+r, "seven+"+r))
			return []movedMergeBaseScan{drops("a copy the merge alone dropped, a PR commit after the merge rewording the copy it kept: it prints", m, w)}
		},
		edits("two copies dropped, one by the PR's reword before the merge and one by the merge, the same reword made after: one prints", w, twice,
			[]string{f("two+"+r, "five+"+w, "seven+"+r)}, f("two+"+r, "seven+"+r), f("two+"+r, "seven+"+r, "eight+"+w), f("two+"+r, "seven+"+r, "eight+"+r)),
		// The count already lets pr's reword take one copy of the merge base's two out.
		func(g *movedMergeBaseGraph) []movedMergeBaseScan {
			g.commit("main", "f", f("two+"+w, "seven+"+w))
			g.cut("pr", "main")
			g.commit("main", "g", "g1\n")
			g.commit("pr", "f", f("two+"+r, "seven+"+w))
			m := g.merge("pr", "main", "f", f("two+"+r))
			return []movedMergeBaseScan{drops("a copy the merge base had, the PR's own commit rewording another: it prints", m, w)}
		},
		func(g *movedMergeBaseGraph) []movedMergeBaseScan {
			g.commit("main", "f", f("three+"+w))
			g.commit("pr", "f", f("seven="+r+" too"))
			m := g.merge("pr", "main", "f", f("three+"+r, "seven="+r+" too"))
			return []movedMergeBaseScan{drops("a base line a merge alone reworded, the PR's own commit editing another line: it prints", m, w)}
		},
		// main's line starts as the one pr edited does, and does not end as it.
		func(g *movedMergeBaseGraph) []movedMergeBaseScan {
			const helper, binary = "seven+the helper reads another file", "seven+the binary reads another file"
			g.commit("main", "f", f(helper))
			g.cut("pr", "main")
			g.commit("main", "f", f("three+"+w, helper))
			g.commit("pr", "f", f(binary))
			m := g.merge("pr", "main", "f", f("three+"+r, binary))
			return []movedMergeBaseScan{drops("a base line a merge alone reworded as the PR's own commit edited another line: it prints", m, w)}
		},
		edits("a line both sides added that the PR's own commit deleted beside a line it edited, dropped: nothing", "", f("two+"+w),
			[]string{f("three=three now changed")}, f("three=three now changed")),
	}
}

// movedMergeBaseOwnUndone: an own edit the PR's commits undid stands for nothing, so the line the merge
// then dropped prints, unless a commit of the PR's own removed it too.
func movedMergeBaseOwnUndone() []movedMergeBaseShape {
	const w, r, third = movedMergeBaseWorded, movedMergeBaseReworded, movedMergeBaseThird
	f, edits := movedMergeBaseF, movedMergeBaseEdits
	added, reworded, else7 := f("two+"+w), f("two+"+r), f("seven+"+r)
	return []movedMergeBaseShape{
		edits("a line the PR's own commit reworded and a later one put back, the merge alone rewording it again: it prints", w, added, []string{reworded, added}, reworded),
		edits("a line the PR's own commits reworded twice and put back, the merge alone rewording it again: it prints", w, added,
			[]string{reworded, f("two+" + third), added}, reworded),
		// pr puts the line in three's place here, so three is the PR's own removal.
		edits("a reword the PR's own commits undid, its new line also added elsewhere, the merge alone deleting the line: it prints", w, added,
			[]string{f("three="+w, "seven+"+r), f("three="+r, "seven+"+r), f("three="+w, "seven+"+r)}, f("three-", "seven+"+r)),
		edits("a reword the PR's own commit undid in two hunks, its new line also elsewhere, the merge alone deleting the line: it prints", w, added,
			[]string{f("two+"+r, "seven+"+r), f("five+"+w, "seven+"+r)}, else7),
		edits("a reword the PR's own commit edited again, the merge dropping the line and keeping another copy of the reword: nothing", "", added,
			[]string{reworded, f("two+"+third, "seven+"+r)}, else7),
		edits("a reword in a file the PR's own commits deleted and made again with the reword's line elsewhere, the merge dropping the line: it prints", w, added,
			[]string{reworded, "", else7}, else7),
		edits("a reword the PR undid by adding the line back, that copy then reworded again, the merge keeping only the first reword: nothing", "", added,
			[]string{reworded, f("two+"+r, "seven+"+w), f("two+"+r, "seven+"+third)}, reworded),
	}
}

// movedMergeBaseOwnMoved: a commit that moves a reworded line does not undo the reword; one that puts the
// line back where another was does.
func movedMergeBaseOwnMoved() []movedMergeBaseShape {
	const w, r = movedMergeBaseWorded, movedMergeBaseReworded
	f, edits := movedMergeBaseF, movedMergeBaseEdits
	added, reworded, moved := f("two+"+w), f("two+"+r), f("seven+"+r)
	return []movedMergeBaseShape{
		edits("a line the PR's own commit reworded and added back lower in the same commit, the merge dropping it: it prints", w, added,
			[]string{f("two+"+r, "seven+"+w)}, reworded),
		edits("a line the PR's own commit reworded and a later one moved, the merge keeping the moved reword: nothing", "", added, []string{reworded, moved}, moved),
		func(g *movedMergeBaseGraph) []movedMergeBaseScan {
			g.commit("pr", "f", added)
			g.commit("main", "f", f("two+"+w, "eight+"+w))
			g.commit("pr", "f", reworded)
			g.commit("pr", "f", moved)
			return []movedMergeBaseScan{movedMergeBaseDrops("a moved reword of the PR's own, the merge also dropping a copy main added that no PR commit touched: it prints",
				g.merge("pr", "main", "f", moved), w)}
		},
	}
}

// movedMergeBaseOwnCopies: a side that holds as many copies as main's gives none of its edits to them.
func movedMergeBaseOwnCopies() []movedMergeBaseShape {
	const w, r = movedMergeBaseWorded, movedMergeBaseReworded
	f, drops := movedMergeBaseF, movedMergeBaseDrops
	// restored is pr's reword of its own line, which its first merge of main puts back.
	restored := func(g *movedMergeBaseGraph) {
		g.commit("pr", "f", f("two+"+w))
		g.commit("pr", "f", f("two+"+r))
		g.commit("main", "g", "g1\n")
		g.merge("pr", "main", "f", f("two+"+w))
		g.commit("pr", "f", f("two+"+w, "seven+"+r))
	}
	return []movedMergeBaseShape{
		func(g *movedMergeBaseGraph) []movedMergeBaseScan {
			restored(g)
			g.commit("main", "f", f("two+"+w))
			m := g.merge("pr", "main", "f", f("seven+"+r))
			return []movedMergeBaseScan{drops("a reword an earlier merge put back, its new line added again, a later merge dropping the line main then added: it prints", m, w)}
		},
		func(g *movedMergeBaseGraph) []movedMergeBaseScan {
			restored(g)
			g.commit("pr", "f", f("seven+"+r))
			g.commit("main", "f", f("two+"+w))
			g.merge("pr", "main", "f", f("seven+"+r))
			return []movedMergeBaseScan{movedMergeBaseClean("a reword an earlier merge put back, then deleted by a PR commit, a later merge dropping the line main then added: nothing")}
		},
		func(g *movedMergeBaseGraph) []movedMergeBaseScan {
			g.commit("pr", "f", f("two+"+w, "seven+"+w))
			g.commit("pr", "f", f("two+"+r, "seven+"+w))
			g.commit("main", "f", f("two+"+w))
			m := g.merge("pr", "main", "f", f("two+"+r))
			return []movedMergeBaseScan{drops("a line the PR added twice, its own commit rewording one copy, main adding one, the merge dropping both sides': it prints", m, w)}
		},
		func(g *movedMergeBaseGraph) []movedMergeBaseScan {
			g.commit("pr", "f", f("two+"+w, "five+"+w, "eight+"+w))
			g.commit("pr", "f", f("two+"+r, "five+"+r, "eight+"+w))
			g.commit("main", "f", f("two+"+w, "five+"+w))
			m := g.merge("pr", "main", "f", f("two+"+r, "five+"+r))
			return []movedMergeBaseScan{drops("a line the PR added three times, its own commit rewording two, main adding two, the merge dropping every one: one prints", m, w)}
		},
	}
}

// movedMergeBaseOwnKept: two lines the PR reworded into one line, one of them put back.
func movedMergeBaseOwnKept() []movedMergeBaseShape {
	const w, r, writes = movedMergeBaseWorded, movedMergeBaseReworded, "the helper writes the file"
	f, edits := movedMergeBaseF, movedMergeBaseEdits
	kept := f("two+"+r, "three+"+writes)
	back := f("two+"+w, "four+"+r)
	return []movedMergeBaseShape{
		edits("two lines the PR's own commits reworded into one line, one put back, the merge keeping the other's reword: nothing", "",
			f("two+"+w, "three+"+writes), []string{kept, f("two+"+r, "three+"+r), kept}, kept),
		edits("rewords of two lines into one, one put back and one of their new lines deleted, the merge dropping both: nothing", "",
			f("two+"+w, "four+"+w, "six+"+writes), []string{f("two+"+r, "four+"+r, "six+"+r), back}, back),
	}
}

// movedMergeBaseSides is a shape where f starts as start on both sides, main makes mains of it, pr commits
// each of prs, and pr's merge of main keeps kept; the scan prints drop, or nothing when it is "".
func movedMergeBaseSides(name, drop, start, mains string, prs []string, kept string) movedMergeBaseShape {
	return func(g *movedMergeBaseGraph) []movedMergeBaseScan {
		g.commit("main", "f", start)
		g.cut("pr", "main")
		g.commit("main", "f", mains)
		for _, f := range prs {
			g.commit("pr", "f", f)
		}
		m := g.merge("pr", "main", "f", kept)
		if drop == "" {
			return []movedMergeBaseScan{movedMergeBaseClean(name)}
		}
		return []movedMergeBaseScan{movedMergeBaseDrops(name, m, drop)}
	}
}

// movedMergeBaseOwnList: each side adds a test to one list line. The head's line with both holds main's
// edit only when both sides edited the same copy of the line.
func movedMergeBaseOwnList() []movedMergeBaseShape {
	const list = "for t in a_test b_test; do echo floor; done"
	const mains = "for t in a_test b_test main_test; do echo floor; done"
	const prs = "for t in a_test b_test pr_test; do echo floor; done"
	const both = "for t in a_test b_test main_test pr_test; do echo floor; done"
	f, sides := movedMergeBaseF, movedMergeBaseSides
	two := f("two+"+list, "seven+"+list)
	return []movedMergeBaseShape{
		sides("a base line the PR's own commit also edited, kept with both edits: nothing", "", f("two+"+list), f("two+"+mains), []string{f("two+" + prs)}, f("two+"+both)),
		sides("the same resolved to the PR's line alone, main's edit lost: it prints", mains, f("two+"+list), f("two+"+mains), []string{f("two+" + prs)}, f("two+"+prs)),
		sides("a line main added beside the line the PR's own commit edited, the merge alone making that edit in it: it prints", mains,
			f("two+"+list), f("two+"+list, "two+"+mains), []string{f("two+" + prs)}, f("two+"+prs, "two+"+both)),
		sides("a line main added in a hunk of its own after removing the line the PR's own commit edited: it prints", mains,
			f("two+"+list), f("two+the list moved below", "seven+"+mains), []string{f("two+" + prs)}, f("two+"+prs, "two+the list moved below", "seven+"+both)),
		sides("a copy main edited while the PR's own commit edited another copy, the merge alone making the PR's edit in it: it prints", mains,
			two, f("two+"+mains, "seven+"+list), []string{f("two+"+list, "seven+"+prs)}, f("two+"+both, "seven+"+prs)),
		sides("a copy main edited and one it deleted, the PR's own commit editing the deleted one, the merge making the PR's edit in main's: it prints", mains,
			two, f("two+"+mains), []string{f("two+"+list, "seven+"+prs)}, f("two+"+both, "seven+"+prs)),
		sides("two copies main made one line of in one hunk, the PR's own commit editing one, the merge making that edit in main's: it prints", mains,
			f("two+"+list, "two+"+list), f("two+"+mains), []string{f("two+"+list, "two+"+prs)}, f("two+"+both)),
		sides("a copy main edited, the PR's own commits adding a copy of their own and editing it, the merge making that edit in main's: it prints", mains,
			f("two+"+list), f("two+"+mains), []string{two, f("two+"+list, "seven+"+prs)}, f("two+"+both, "seven+"+prs)),
		sides("three copies, main editing two and the PR's own commit two, sharing one, the merge making the PR's edit in both of main's: one prints", mains,
			f("two+"+list, "five+"+list, "eight+"+list), f("two+"+mains, "five+"+mains, "eight+"+list),
			[]string{f("two+"+list, "five+"+prs, "eight+"+prs)}, f("two+"+both, "five+"+both, "eight+"+prs)),
	}
}

// movedMergeBaseOwnRun: the PR's own deletion of the copy main edited is no edit of it, and a line that
// extends main's uses up the PR's edit.
func movedMergeBaseOwnRun() []movedMergeBaseShape {
	const old, slow, fast, fresh, freshSlow = "run the old checks", "run the old slow checks", "run the old fast checks", "run the new checks", "run the new slow checks"
	f, sides := movedMergeBaseF, movedMergeBaseSides
	two := f("two+"+old, "seven+"+old)
	return []movedMergeBaseShape{
		sides("a copy main edited that the PR's own commit deleted, the PR rewording another, the merge making that reword in main's: it prints", slow,
			two, f("two+"+slow, "seven+"+old), []string{f("seven+" + fresh)}, f("two+"+freshSlow, "seven+"+fresh)),
		sides("a copy main edited that the PR's own commits edited and then deleted, the PR rewording another, the merge making that reword in main's: it prints", slow,
			two, f("two+"+slow, "seven+"+old), []string{f("two+run the cheap checks", "seven+"+old), f("seven+" + old), f("seven+" + fresh)}, f("two+"+freshSlow, "seven+"+fresh)),
		sides("two copies main edited, one also by the PR's own commit, the merge extending that one and making the PR's edit in the other: it prints", fast,
			two, f("two+"+slow, "seven+"+fast), []string{f("two+"+fresh, "seven+"+old)}, f("two+run the old new slow checks", "seven+run the new fast checks")),
	}
}

// movedMergeBaseOwnLeft: a line that reads as the one the PR edited, and is another.
func movedMergeBaseOwnLeft() []movedMergeBaseShape {
	const checks, tooMany, one = "run old checks here", "run old expensive checks here", "run old expensive check here"
	const fast, fastToo = "run fast checks here", "run fast expensive checks here"
	f, sides := movedMergeBaseF, movedMergeBaseSides
	return []movedMergeBaseShape{
		sides("a base line f had when the PR's own commit edited another, the merge alone making that edit in it: it prints", tooMany,
			f("two+"+checks, "seven+"+tooMany), f("seven+"+tooMany), []string{f("two+"+fast, "seven+"+tooMany)}, f("two+"+fast, "seven+"+fastToo)),
		sides("a line main's hunk made of the line next to the one the PR's own commit edited, the merge alone making that edit in it: it prints", tooMany,
			movedMergeBaseThree(checks, one), movedMergeBaseThree("nothing to run", tooMany), []string{movedMergeBaseThree(fast, one)},
			movedMergeBaseThree(fast, "nothing to run", fastToo)),
	}
}

// movedMergeBaseStoryFile: --own <path>, the PR's own story file, whose lines go with it when the head
// deletes it, and no other file's.
func movedMergeBaseStoryFile() []movedMergeBaseShape {
	const s, other = "board/stories/s.md", "board/stories/t.md"
	three := movedMergeBaseThree
	kept := three("three-pr", "three-main", "main-added")
	// stories is s.md and t.md on both sides, main adding fix: true to each and replacing three.
	stories := func(g *movedMergeBaseGraph) {
		g.commit("main", s, "status: ready\nx\n", other, "status: ready\ny\n")
		g.cut("pr", "main")
		g.commit("main", s, "status: ready\nfix: true\nx\n", other, "status: ready\nfix: true\ny\n")
		g.commit("main", "f", three("three-main", "main-added"))
		g.commit("pr", "f", three("three-pr"))
	}
	const mainT = "status: ready\nfix: true\ny\n"
	prints := func(name, line string, own string) movedMergeBaseScan {
		return movedMergeBaseScan{name: name, base: "main", head: "pr", args: []string{"--own", own}, lines: []string{line}, code: 1}
	}
	return []movedMergeBaseShape{
		func(g *movedMergeBaseGraph) []movedMergeBaseScan {
			stories(g)
			m := g.merge("pr", "main", "f", kept, other, mainT, s, "")
			return []movedMergeBaseScan{prints("own story file: --own naming another story's file: the line prints", m+":7 "+s+": fix: true", other)}
		},
		func(g *movedMergeBaseGraph) []movedMergeBaseScan {
			stories(g)
			g.commit("pr", s, "")
			g.merge("pr", "main", "f", kept, other, mainT, s, "")
			return []movedMergeBaseScan{movedMergeBaseClean("a file the PR's own commit deleted, a line main added to it: nothing with no --own")}
		},
		func(g *movedMergeBaseGraph) []movedMergeBaseScan {
			stories(g)
			m := g.merge("pr", "main", "f", three("three-pr", "three-main"), other, mainT, s, "")
			return []movedMergeBaseScan{prints("own story file deleted, and the merge drops a base line of another file: that line prints", m+":7 f: main-added", s)}
		},
		func(g *movedMergeBaseGraph) []movedMergeBaseScan {
			stories(g)
			m := g.merge("pr", "main", "f", kept, other, "", s, "")
			return []movedMergeBaseScan{prints("own story file deleted, and the merge deletes another story's file: only the line main added to it prints", m+":7 "+other+": fix: true", s)}
		},
	}
}
