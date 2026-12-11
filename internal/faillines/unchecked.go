package faillines

import "slices"

// PR is what Unchecked reads of a pull request: its diff, the diffs of its stacked parents (each
// parent's diff from its base to the newest parent commit the PR holds, one after another, empty for a
// PR that is not stacked), its body and its URL, which each line it gives names.
type PR struct {
	Diff, Parents, Body, URL string
}

// The words of a rules-unchecked line, around the test's name and the PR's URL.
const (
	uncheckedHead = "  rules-unchecked: "
	uncheckedMid  = " has no FAIL line in the PR body (log-finding --reviewer ci rules-unchecked "
	uncheckedTail = " …)"
)

// uncheckedParent is a test a stacked parent adds: the file's new path, the kind and the name.
type uncheckedParent struct {
	path string
	Test
}

// uncheckedNeed is a test that needs a FAIL line: what the line names, and the patterns of which a
// FAIL line of the body may match one.
type uncheckedNeed struct {
	name string
	pats []Matcher
}

// Unchecked is fail_lines' rule: a rules-unchecked line for each test pr's diff creates when no line
// of its body holds both FAIL and a pattern of that test, in diff order. A test is new when a line the
// diff adds names it and no test line the diff removes, in any file, names the same kind and name: the
// PR changed its lines or moved it. A test a stacked parent's diff adds, in the same file under the
// same name, is the parent's, and needs no line here. A new tests/*_test.sh file is one test, named by
// its path, unless a parent creates it: a FAIL line naming the file (FilePat) or one of its checks
// covers it. A name already listed is listed once.
func Unchecked(pr PR) []string {
	files := Split(pr.Diff)
	removed := map[Test]bool{}
	for _, f := range files {
		for _, t := range Named(uncheckedPath(f.Old), f.Lines, '-') {
			removed[t] = true
		}
	}
	parent, parentNew := map[uncheckedParent]bool{}, map[string]bool{}
	for _, f := range Split(pr.Parents) {
		p := uncheckedPath(f.New)
		for _, t := range Named(p, f.Lines, '+') {
			parent[uncheckedParent{p, t}] = true
		}
		if f.Old == nil && Kind(p) == KindShell {
			parentNew[p] = true
		}
	}
	var need []uncheckedNeed
	for _, f := range files {
		p := uncheckedPath(f.New)
		var added []Test
		for _, t := range Named(p, f.Lines, '+') {
			if !parent[uncheckedParent{p, t}] {
				added = append(added, t)
			}
		}
		// A file a parent creates is not new in this PR: each check the parent lacks is a test of its own.
		if f.Old == nil && Kind(p) == KindShell && !parentNew[p] {
			pats := []Matcher{FilePat(p)}
			for _, t := range added {
				pats = append(pats, NamePat(t.Name))
			}
			need = append(need, uncheckedNeed{p, pats})
			continue
		}
		for _, t := range added {
			if !removed[t] && !uncheckedListed(need, t.Name) {
				need = append(need, uncheckedNeed{t.Name, []Matcher{NamePat(t.Name)}})
			}
		}
	}
	var out []string
	for _, n := range need {
		if !Covered(n.pats, pr.Body) {
			out = append(out, uncheckedHead+n.name+uncheckedMid+pr.URL+uncheckedTail)
		}
	}
	return out
}

// uncheckedPath is a File's path, or "" for none, which has no kind, as the Python's None has none.
func uncheckedPath(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// uncheckedListed is whether need already names name, a test's or a new file's.
func uncheckedListed(need []uncheckedNeed, name string) bool {
	return slices.ContainsFunc(need, func(n uncheckedNeed) bool { return n.name == name })
}

// Splitlines is Python's str.splitlines(): s cut at each line break Python knows, \r\n as one, with no
// empty line after a last break. The findings command reads a note's first line with it.
func Splitlines(s string) []string { return namesSplitlines(s) }
