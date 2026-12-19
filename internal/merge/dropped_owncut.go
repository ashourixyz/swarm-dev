package merge

// A line the PR's own commits removed, for the dropped-lines check. A dropped line does not print for
// the copies an ordinary commit of the PR's own (one in <base>..<head> that is not a merge) removed
// from its file, when that commit's parent held at least as many copies of the line as the base side
// of the merge that dropped it. The removal is then an edit of the PR's own, made in a commit and not
// by a merge's resolution. It covers a stacked build whose own commit rewrote its parent's lines
// before the parent's squash reached the base, and whose merge of the base kept the rewrite
// (https://github.com/ashourixyz/swarm-dev/pull/1083). It also covers a build that put a dropped line
// back and then removed it in a commit of its own (https://github.com/ashourixyz/swarm-dev/pull/1649).
// A copy the base added that the PR's side never held clears only inside code the PR's own commit deleted
// (droppedDeletion, the last part of this file); any other still prints, since no commit's parent held it.
// A removal that a later commit or merge undid, by adding copies of the line back, clears nothing, and
// neither does one whose copies the PR's own edits already cleared (droppedExtended). A removal the
// merge's PR side holds clears a line only where the merge base of the merge's sides has no copy of
// it, as for the PR's own edits: with a copy there, the merge's count (droppedOwed) already lets the
// PR remove one, and a copy the PR added and removed again cannot be told from a copy the base added.
// It clears only as many as that side held fewer than the merge's base side: a side that still held
// every copy the base did dropped none of them before the merge. A removal after the merge must come after it, so a removal on a
// branch the merge neither holds nor comes before clears nothing. Only the head key's own name for the
// file is read, from the file's last making there, so a file the PR renamed is not followed, and
// another file at that name, an old one or a later one, never stands for it.

import (
	"bytes"
	"slices"
	"strings"
)

// droppedCutCommit is one commit of the PR's history, its first parent, and whether it is a merge.
type droppedCutCommit struct {
	sha, parent string
	merge       bool
}

// droppedCuts reads the PR's own commits for droppedOwnCut: the parents of each commit in the range,
// its commits that touch each set of names, each file read at a commit, and which commits are on which.
type droppedCuts struct {
	own     *droppedOwn
	parents map[string][]string           // each commit of <base>..<head> to its parents; nil until read
	commits map[string][]droppedCutCommit // per file name
	files   map[droppedAt]*droppedCounts  // each path read at a commit, counted; nil where it has none
	on      map[[2]string]bool            // whether a commit is on another
	short   map[droppedSideKey]int        // per merge's PR side and line, the removals it holds used so far
	inside  map[droppedInsideKey]*droppedCounts
	added   map[string]bool // the words of each line the PR's diff adds; nil until read
}

// droppedSideKey is a merge's PR side and one head key: a key of droppedCuts' short.
type droppedSideKey struct {
	side string
	key  droppedHeadKey
}

// droppedRemoval is one of the PR's own commits' removal of a line: the commit, its parent's copies of
// it and its own, the copies it removed that no later commit has added back and no entry has used
// yet.
type droppedRemoval struct {
	sha          string
	before, left int
}

// droppedOwnCut is kept less the copies the PR's own commits removed (this file's rule). kept is what
// droppedExtended left to print, and cleared what it cleared, both in left's order. Per head key, it
// reads the removals of the PR's own commits from the key's file, under the key's name for it. Each
// cleared entry of the key first uses up one copy of a removal it could stand for (use), since an edit
// that cleared it also removed the line. Then, in kept's order, an entry that can use one does not
// print. Of those left, an entry that can use up a line the base added inside code the PR's own commits
// deleted (useInside) does not print either, once each entry cleared before has used up one.
func droppedOwnCut(kept, cleared []droppedEntry, own *droppedOwn) ([]droppedEntry, error) {
	if own == nil || len(kept) == 0 {
		return kept, nil
	}
	c := &droppedCuts{own: own, commits: map[string][]droppedCutCommit{}, files: map[droppedAt]*droppedCounts{},
		on: map[[2]string]bool{}, short: map[droppedSideKey]int{}, inside: map[droppedInsideKey]*droppedCounts{}}
	cuts := map[droppedHeadKey][]*droppedRemoval{}
	for _, e := range kept {
		k := e.key()
		if _, read := cuts[k]; read {
			continue
		}
		got, err := c.removals(k.file, []byte(k.text))
		if err != nil {
			return nil, err
		}
		cuts[k] = got
	}
	for _, e := range cleared {
		if _, err := c.use(cuts[e.key()], e); err != nil {
			return nil, err
		}
	}
	var left []droppedEntry
	done := slices.Clone(cleared)
	for _, e := range kept {
		used, err := c.use(cuts[e.key()], e)
		if err != nil {
			return nil, err
		}
		if used {
			done = append(done, e)
		} else {
			left = append(left, e)
		}
	}
	return c.outside(left, done)
}

// use uses up one copy of the first of cuts that can stand for e, and reports whether there was one. A
// removal can where it has a copy left and its parent held at least as many copies as e's merge's base
// side does. Where e's merge's PR side holds the removal's commit, the merge base of the merge's sides
// (its root) must have no copy of the line, and the removals that side holds stand for no more of e's
// line than that side held fewer copies than the base side. A removal that side does not hold must come after
// e's merge. An entry with no origin uses none.
func (c *droppedCuts) use(cuts []*droppedRemoval, e droppedEntry) (bool, error) {
	if e.origin == nil {
		return false, nil
	}
	base, root := e.origin.base.of(e.text), e.origin.root.of(e.text)
	at := droppedSideKey{side: e.origin.pr, key: e.key()}
	for _, r := range cuts {
		if r.left == 0 || r.before < base {
			continue
		}
		held, err := c.holds(e.origin.pr, r.sha)
		if err != nil {
			return false, err
		}
		if held && (root > 0 || c.short[at] >= base-e.origin.side.of(e.text)) {
			continue
		}
		if !held {
			after, err := c.holds(r.sha, e.origin.scan.merge)
			if err != nil {
				return false, err
			}
			if !after {
				continue
			}
		}
		if held {
			c.short[at]++
		}
		r.left--
		return true, nil
	}
	return false, nil
}

// holds reports whether commit rev is on side, read once per pair.
func (c *droppedCuts) holds(side, rev string) (bool, error) {
	key := [2]string{side, rev}
	if got, ok := c.on[key]; ok {
		return got, nil
	}
	got, err := c.own.git.ancestor(rev, side)
	if err != nil {
		return false, err
	}
	c.on[key] = got
	return got, nil
}

// removals is each removal of text by the PR's own commits that touch names and still stands, oldest
// first. It reads the commits that change the file at name (touching), oldest first, each against its
// first parent, counting text's copies there. An ordinary commit with fewer copies than its
// parent is a removal: the parent's copies and the difference. A commit or merge with more copies than
// its first parent added them back, and takes that many copies off the standing removals, the newest
// first. A merge's own removal is never one. A commit that makes or deletes the file at name ends the
// removals before it, which were of another file there, or of this one before it was deleted. Where
// the head has no such file, an ordinary commit's deletion of it is itself a removal of every copy.
func (c *droppedCuts) removals(file droppedHeadFile, text []byte) ([]*droppedRemoval, error) {
	commits, err := c.touching(file.name)
	if err != nil {
		return nil, err
	}
	var got []*droppedRemoval
	for _, x := range commits {
		was, err := c.read(x.parent, []byte(file.name))
		if err != nil {
			return nil, err
		}
		now, err := c.read(x.sha, []byte(file.name))
		if err != nil {
			return nil, err
		}
		before, after := was.of(text), now.of(text)
		if was == nil || now == nil {
			got = nil
			if now == nil && before > 0 && !x.merge && !file.headHas {
				got = append(got, &droppedRemoval{sha: x.sha, before: before, left: before})
			}
			continue
		}
		if before > after && !x.merge {
			got = append(got, &droppedRemoval{sha: x.sha, before: before, left: before - after})
		}
		for back := after - before; back > 0 && len(got) > 0; {
			last := got[len(got)-1]
			n := min(back, last.left)
			last.left, back = last.left-n, back-n
			if last.left == 0 {
				got = got[:len(got)-1]
			}
		}
	}
	return got, nil
}

// touching is the commits of the PR's history that change the file at name, oldest first, each with its
// first parent: `git rev-list --topo-order --reverse --full-history <base>..<head>` limited to them, so
// a merge that took one side's file whole hides no commit of the other side. Each commit's parents are
// its own (allParents), never the ones a limited rev-list rewrites: those can make a merge look like an
// ordinary commit. A commit with no parent removes and adds back nothing.
func (c *droppedCuts) touching(name string) ([]droppedCutCommit, error) {
	if got, ok := c.commits[name]; ok {
		return got, nil
	}
	parents, err := c.allParents()
	if err != nil {
		return nil, err
	}
	list := c.own.git.run("--literal-pathspecs", "rev-list", "--topo-order", "--reverse", "--full-history",
		"--end-of-options", c.own.base+".."+c.own.head, "--", name)
	if list.code != 0 {
		return nil, droppedStopf("cannot list the PR's own commits in %s..%s: %s",
			droppedArgText(c.own.base), droppedArgText(c.own.head), list.errLine)
	}
	var got []droppedCutCommit
	for _, sha := range strings.Fields(string(list.stdout)) {
		if ps := parents[sha]; len(ps) > 0 {
			got = append(got, droppedCutCommit{sha: sha, parent: ps[0], merge: len(ps) > 1})
		}
	}
	c.commits[name] = got
	return got, nil
}

// allParents is each commit of <base>..<head> to its parents, from `git rev-list --parents`, read once.
func (c *droppedCuts) allParents() (map[string][]string, error) {
	if c.parents != nil {
		return c.parents, nil
	}
	list := c.own.git.run("rev-list", "--parents", "--end-of-options", c.own.base+".."+c.own.head, "--")
	if list.code != 0 {
		return nil, droppedStopf("cannot list the parents of the PR's commits in %s..%s: %s",
			droppedArgText(c.own.base), droppedArgText(c.own.head), list.errLine)
	}
	c.parents = map[string][]string{}
	for _, line := range strings.Split(string(list.stdout), "\n") {
		if ids := strings.Fields(line); len(ids) > 0 {
			c.parents[ids[0]] = ids[1:]
		}
	}
	return c.parents, nil
}

// read is path's lines at rev counted, read once: nil where rev has no such path, as git cat-file
// cannot read the blob and git ls-tree, with the path taken literally, lists nothing there. Where
// ls-tree fails or lists something, such as a folder, it stops with cat-file's line.
func (c *droppedCuts) read(rev string, path []byte) (*droppedCounts, error) {
	key := droppedAt{rev: rev, path: string(path)}
	if got, ok := c.files[key]; ok {
		return got, nil
	}
	var got *droppedCounts
	blob := c.own.git.run("cat-file", "blob", rev+":"+string(path))
	if blob.code == 0 {
		got = droppedCount(bytes.Split(blob.stdout, []byte("\n")))
	} else {
		listed := c.own.git.run("--literal-pathspecs", "ls-tree", "--name-only", "-z", rev, "--", string(path))
		if listed.code != 0 || len(listed.stdout) > 0 {
			return nil, droppedStopf("cannot read %s at %s, one of the PR's own commits or its parent: %s",
				path, droppedShort(rev), blob.errLine)
		}
	}
	c.files[key] = got
	return got, nil
}

// droppedDeletion is the code one ordinary commit of the PR's own deleted from a file, as far as the
// deletion still stands. What the base's file then holds inside it goes with it: a line the base added
// there, as to bash that a port deletes, and the deleted code itself, as where a parent's squash brings the
// base a file the build's own commit had deleted (https://github.com/ashourixyz/swarm-dev/pull/2363).
type droppedDeletion struct {
	parent string          // the commit's first parent
	name   string          // the file's name there
	lines  [][]byte        // its lines there
	gone   map[int]bool    // the numbers of those the commit removed and every later commit of the PR (since) lacks
	whole  bool            // the commit deleted the file, and no later one has it
	added  map[string]bool // the lines the PR's diff adds, by their words (adds)
}

// droppedInsideKey is a key of droppedCuts' inside: a merge and a file.
type droppedInsideKey struct {
	merge string
	file  droppedFile
}

// outside is left less the entries whose line stands inside code the PR's own commits deleted (useInside).
// done, the entries cleared before, first use up such lines, since one of them may be that line.
func (c *droppedCuts) outside(left, done []droppedEntry) ([]droppedEntry, error) {
	if len(left) == 0 {
		return nil, nil
	}
	for _, e := range done {
		if _, err := c.useInside(e); err != nil {
			return nil, err
		}
	}
	var out []droppedEntry
	for _, e := range left {
		used, err := c.useInside(e)
		if err != nil {
			return nil, err
		}
		if !used {
			out = append(out, e)
		}
	}
	return out, nil
}

// useInside uses up one copy of e's line that the base side of e's merge has gained, since the merge base
// of the merge's sides, inside code the PR's own commits deleted, and reports whether there was one.
func (c *droppedCuts) useInside(e droppedEntry) (bool, error) {
	if e.origin == nil {
		return false, nil
	}
	s := e.origin.scan
	key := droppedInsideKey{merge: s.merge, file: droppedFileOf(e.origin.path, e.origin.after)}
	lines, read := c.inside[key]
	if !read {
		var err error
		if lines, err = c.insideOf(s, e.origin.path, e.origin.after); err != nil {
			return false, err
		}
		c.inside[key] = lines
	}
	if lines.of(e.text) == 0 {
		return false, nil
	}
	lines.take(e.text)
	return true, nil
}

// insideOf is the lines of a file that stand inside code the PR's own commits deleted at the base side of
// s's merge, less those that stood there at the merge base of its sides, which an earlier merge answers
// for. There are none where the sides, or base and head, have no merge base.
func (c *droppedCuts) insideOf(s *droppedScan, path, after []byte) (*droppedCounts, error) {
	if !s.hasMB || s.mergeBase == "" {
		return nil, nil
	}
	name := path
	if len(after) > 0 {
		name = after
	}
	dels, err := c.deletions(s, name)
	if err != nil || len(dels) == 0 {
		return nil, err
	}
	var at [2]*droppedCounts
	for i, rev := range []string{s.sides.base, s.mb} {
		if at[i], err = c.insideAt(s, dels, rev, path, after); err != nil {
			return nil, err
		}
	}
	return at[0].minus(at[1]), nil
}

// droppedAround is how many lines each way around a change must be deleted for it to sit inside a deletion:
// the context git diff gives a hunk.
const droppedAround = 3

// deletions is what each ordinary commit of the PR's own that the PR side of s's merge holds deleted from
// the file at name and that still stands, less what is no block of deleted code (blocks). A line that
// stands again in a later commit's file, the merge's and any after it included (since), was put back, so it
// does not count, even where a commit then took it out again. Each change to the file on the way from the
// deletion to the head is one of those commits, so the merge and the head need no read of their own.
func (c *droppedCuts) deletions(s *droppedScan, name []byte) ([]droppedDeletion, error) {
	commits, err := c.touching(string(name))
	if err != nil {
		return nil, err
	}
	added, err := c.adds(s)
	if err != nil {
		return nil, err
	}
	var got []droppedDeletion
	for i, x := range commits {
		if x.merge {
			continue
		}
		held, err := c.holds(s.sides.pr, x.sha)
		if err != nil {
			return nil, err
		}
		if !held {
			continue
		}
		lines, err := s.reads.read(x.parent, name)
		if err != nil {
			return nil, err
		}
		if lines == nil { // the commit made the file
			continue
		}
		lines = droppedNoEnd(lines)
		d := droppedDeletion{parent: x.parent, name: string(name), lines: lines, gone: map[int]bool{}, whole: true, added: added}
		for n := range lines {
			d.gone[n+1] = true
		}
		since, err := c.since(x.sha, commits[i+1:])
		if err != nil {
			return nil, err
		}
		for _, rev := range append([]string{x.sha}, since...) {
			if !d.stands() {
				break
			}
			if err := d.lacking(s, rev); err != nil {
				return nil, err
			}
		}
		d.blocks()
		if d.stands() {
			got = append(got, d)
		}
	}
	return got, nil
}

// since is each of later, commits of the PR that touch one file, that comes after rev in its history.
func (c *droppedCuts) since(rev string, later []droppedCutCommit) ([]string, error) {
	var got []string
	for _, x := range later {
		after, err := c.holds(x.sha, rev)
		if err != nil {
			return nil, err
		}
		if after {
			got = append(got, x.sha)
		}
	}
	return got, nil
}

// stands reports whether anything d deleted is still gone: a line, or a whole file, which may be empty.
func (d *droppedDeletion) stands() bool { return d.whole || len(d.gone) > 0 }

// lacking keeps in d only the lines that git diff removes from d's file to rev's file of the same name:
// all of them where rev has no such file.
func (d *droppedDeletion) lacking(s *droppedScan, rev string) error {
	now, err := s.reads.read(rev, []byte(d.name))
	if err != nil || now == nil {
		return err
	}
	d.whole = false
	hunks, err := s.hunks(droppedNoContext, d.parent, []byte(d.name), rev, []byte(d.name))
	if err != nil {
		return err
	}
	still, at := map[int]bool{}, 0
	for _, line := range hunks {
		if start, _, ok := droppedHunkAt(line, '-'); ok {
			at = start
			continue
		}
		switch {
		case strings.HasPrefix(line, "-"):
			still[at] = d.gone[at]
			at++
		case strings.HasPrefix(line, " "): // a config can add context
			at++
		}
	}
	for n := range d.gone {
		if !still[n] {
			delete(d.gone, n)
		}
	}
	return nil
}

// insideAt is the lines of rev's file, under rev's own name for it, that stand inside one of dels (holds):
// each line once, however many of dels it is inside. It is nil where rev has no such file.
func (c *droppedCuts) insideAt(s *droppedScan, dels []droppedDeletion, rev string, path, after []byte) (*droppedCounts, error) {
	name, lines, err := s.reads.named(rev, path, after)
	if err != nil || lines == nil {
		return nil, err
	}
	at := map[int]bool{}
	for _, d := range dels {
		hunks, err := s.hunks(droppedNoContext, d.parent, []byte(d.name), rev, name)
		if err != nil {
			return nil, err
		}
		if len(hunks) == 0 && !slices.EqualFunc(d.lines, droppedNoEnd(lines), bytes.Equal) {
			continue // git gives no lines for files it takes as binary, so none can be placed
		}
		for _, n := range d.holds(hunks) {
			at[n] = true
		}
	}
	got := droppedCount(nil)
	for n := range at {
		got.add(lines[n-1], 1)
	}
	return got, nil
}

// droppedNoEnd is lines, a file split at each newline, less the empty one a split leaves after the last.
func droppedNoEnd(lines [][]byte) [][]byte {
	if n := len(lines); n > 0 && len(lines[n-1]) == 0 {
		return lines[:n-1]
	}
	return lines
}

// holds is the numbers, in the file hunks (-U0) leads to from d's file, of each line inside d's deletion:
// each line of the deleted code that file has too, as a parent's squash brings it, and each line a hunk
// adds inside it (surrounds).
func (d *droppedDeletion) holds(hunks []string) []int {
	var got []int
	old, now, in := 1, 1, false
	both := func() { // a line both files have
		if d.gone[old] {
			got = append(got, now)
		}
		old, now = old+1, now+1
	}
	for _, line := range hunks {
		if start, n, ok := droppedHunkAt(line, '-'); ok {
			if n == 0 { // git names the line before a hunk that removes none
				start++
			}
			for old < start {
				both()
			}
			in = d.surrounds(start, start+n)
			continue
		}
		switch {
		case strings.HasPrefix(line, "+"):
			if in {
				got = append(got, now)
			}
			now++
		case strings.HasPrefix(line, "-"):
			old++
		case strings.HasPrefix(line, " "): // a config can add context
			both()
		}
	}
	for old <= len(d.lines) {
		both()
	}
	return got
}

// surrounds reports whether a change to d's file that takes the place of its lines from up to to, none
// where the two are the same, sits inside the code d deleted: d deleted those lines, the
// droppedAround lines each way around them, and the line just before and just after, so a line added past
// the file's first or last line is beside the deletion, unless d deleted the whole file. It does not where
// the PR's diff adds those lines elsewhere (droppedMoved), as the change may then be lost.
func (d *droppedDeletion) surrounds(from, to int) bool {
	if !d.whole && (!d.gone[from-1] || !d.gone[to]) {
		return false
	}
	first, end := max(1, from-droppedAround), min(len(d.lines)+1, to+droppedAround)
	for n := first; n < end; n++ {
		if !d.gone[n] {
			return false
		}
	}
	return !droppedMoved(d.lines[first-1:end-1], d.added)
}

// blocks takes out of d each run of lines that is no block of deleted code: one that the PR's diff adds
// elsewhere, which the commit moved or rewrote, and, unless d deleted the whole file, one too short to hold
// a change with droppedAround lines each way, which is an edit of those lines.
func (d *droppedDeletion) blocks() {
	for from := 1; from <= len(d.lines); from++ {
		to := from
		for d.gone[to] {
			to++
		}
		moved := droppedMoved(d.lines[from-1:to-1], d.added)
		if moved || !d.whole && to-from < 2*droppedAround {
			for n := from; n < to; n++ {
				delete(d.gone, n)
			}
		}
		d.whole = d.whole && !moved
		from = to
	}
}

// droppedMoved reports whether added, the PR's diff's added lines by their words (adds), holds at least
// half of lines: of those of droppedExtendedWords words or more, as a } or a fi is added anywhere, or
// where there are none, of those with a word.
func droppedMoved(lines [][]byte, added map[string]bool) bool {
	for _, least := range []int{droppedExtendedWords, 1} {
		n, back := 0, 0
		for _, line := range lines {
			if len(droppedWords(line)) < least {
				continue
			}
			n++
			if added[droppedWording(line)] {
				back++
			}
		}
		if n > 0 {
			return 2*back >= n
		}
	}
	return false
}

// droppedWording is line's words joined by one space, so a line re-indented reads the same.
func droppedWording(line []byte) string {
	return string(bytes.Join(droppedWords(line), []byte(" ")))
}

// adds is the wording of each line the PR's diff, from the merge base of base and head to the head, adds
// in any file, a renamed file's lines all counted as added, and a binary one's read as text. Read once.
func (c *droppedCuts) adds(s *droppedScan) (map[string]bool, error) {
	if c.added != nil {
		return c.added, nil
	}
	d := c.own.git.run("diff", "-U0", "--text", "--no-renames", "--no-color", "--no-ext-diff", "--no-textconv",
		"--src-prefix=a/", "--dst-prefix=b/", "--end-of-options", s.mergeBase, s.head, "--")
	if d.code != 0 {
		return nil, droppedStopf("cannot read the PR's diff from %s to %s: %s",
			droppedShort(s.mergeBase), droppedArgText(droppedShort(s.head)), d.errLine)
	}
	changes, err := droppedHunks(d.stdout)
	if err != nil {
		return nil, err
	}
	c.added = map[string]bool{}
	for _, h := range changes {
		for _, line := range h.put {
			c.added[droppedWording(line)] = true
		}
	}
	return c.added, nil
}
