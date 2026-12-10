package merge

// A line the PR's own commits removed, for the dropped-lines check. A dropped line does not print for
// the copies an ordinary commit of the PR's own (one in <base>..<head> that is not a merge) removed
// from its file, when that commit's parent held at least as many copies of the line as the base side
// of the merge that dropped it. The removal is then an edit of the PR's own, made in a commit and not
// by a merge's resolution. It covers a stacked build whose own commit rewrote its parent's lines
// before the parent's squash reached the base, and whose merge of the base kept the rewrite
// (https://github.com/ashourixyz/swarm-dev/pull/1083). It also covers a build that put a dropped line
// back and then removed it in a commit of its own (https://github.com/ashourixyz/swarm-dev/pull/1649).
// A copy the base added that the PR's side never held still prints, since no commit's parent held it.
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
// print.
func droppedOwnCut(kept, cleared []droppedEntry, own *droppedOwn) ([]droppedEntry, error) {
	if own == nil || len(kept) == 0 {
		return kept, nil
	}
	c := &droppedCuts{own: own, commits: map[string][]droppedCutCommit{}, files: map[droppedAt]*droppedCounts{},
		on: map[[2]string]bool{}, short: map[droppedSideKey]int{}}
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
	for _, e := range kept {
		used, err := c.use(cuts[e.key()], e)
		if err != nil {
			return nil, err
		}
		if !used {
			left = append(left, e)
		}
	}
	return left, nil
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
