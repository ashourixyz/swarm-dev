package merge

// The PR's own edits, for the dropped-lines check: the rules the Python helper it replaced gained in
// tag v0.34.0 (bin/lib's dropped_lines there), its own_edits, Edits, hunks, like, common and rebased,
// and scan's base_edits, base_edited and base_hunks, with tag v0.35.0's moved line in Edits.made. A printed line of droppedExtendedWords words or
// more that the head holds with an edit of the PR's own commits made in it does not print
// (droppedExtended's ours, in dropped_counts.go).

import (
	"bytes"
	"cmp"
	"slices"
	"sort"
	"strings"
)

const (
	// droppedLikeBytes is the most of a line droppedLike compares: its time grows with the square of a
	// line's length, and a hunk compares up to droppedOwnHunkLines squared pairs, so long repetitive
	// lines would stall the check.
	droppedLikeBytes = 160
	// droppedOwnHunkLines is the most removed, or added, lines a hunk may have for its edits to count:
	// each added line is weighed against every removed one, so a rewrite of a whole file would cost
	// its square.
	droppedOwnHunkLines = 50
	// droppedCommitSep is the byte --format=%x00%H puts before each commit's SHA in git log's output.
	droppedCommitSep = 0
)

// The two passes over the PR's own commits: its plain commits, which make edits, then its merges, which
// only retire them.
const (
	droppedNoMerges = "--no-merges"
	droppedMerges   = "--merges"
)

// droppedChange is one hunk of a -U0 diff (the Python's hunks yields it): the file the +++ line names,
// or the --- line for a deletion (hasFile false where neither names one), and the lines it removed and
// added.
type droppedChange struct {
	file     []byte
	hasFile  bool
	cut, put [][]byte
}

// droppedHunks is the Python's hunks: each hunk of a -U0 diff, the file as its +++ line names it, or
// its --- line for a deletion. A context line, which a config's diff.interHunkContext can still put
// in, is neither removed nor added. A hunk with no lines on either side comes at its header. On a
// header path droppedUnquote cannot read, it gives the hunks before it with the error, where the
// Python raises.
func droppedHunks(diff []byte) ([]droppedChange, error) {
	var (
		got                []droppedChange
		file, before       []byte
		hasFile, hasBefore bool
		header             bool
		oldLeft, newLeft   int
		cut, put           [][]byte
	)
	for _, line := range bytes.Split(diff, []byte("\n")) {
		if oldLeft > 0 || newLeft > 0 {
			switch string(line[:min(1, len(line))]) {
			case "-":
				cut = append(cut, line[1:])
				oldLeft--
			case "+":
				put = append(put, line[1:])
				newLeft--
			case `\`:
			default:
				oldLeft, newLeft = oldLeft-1, newLeft-1
			}
			if oldLeft == 0 && newLeft == 0 {
				got = append(got, droppedChange{file: file, hasFile: hasFile, cut: cut, put: put})
			}
			continue
		}
		switch {
		case bytes.HasPrefix(line, []byte("diff --git ")):
			file, before, hasFile, hasBefore, header = nil, nil, false, false, true
		case header && (bytes.HasPrefix(line, []byte("--- ")) || bytes.HasPrefix(line, []byte("+++ "))):
			name, err := droppedUnquote(bytes.TrimRight(line[4:], "\t"))
			if err != nil {
				return got, err
			}
			if bytes.HasPrefix(line, []byte("--- ")) {
				before, hasBefore = droppedName(name, "a/")
			} else if file, hasFile = droppedName(name, "b/"); !hasFile { // /dev/null: a deletion
				file, hasFile = before, hasBefore
			}
		case header || hasFile:
			if m := droppedHunk.FindSubmatchIndex(line); m != nil {
				header, cut, put = false, nil, nil
				oldLeft, newLeft = droppedHunkCount(line, m[2], m[3]), droppedHunkCount(line, m[4], m[5]) // outcome-scan: ok m holds droppedHunk's submatch offsets in a line of a git diff, not a row of events.tsv
				if oldLeft == 0 && newLeft == 0 {
					got = append(got, droppedChange{file: file, hasFile: hasFile, cut: cut, put: put})
				}
			}
		}
	}
	return got, nil
}

// droppedLike is how alike lines a and b are, from 0 to 1, from their first droppedLikeBytes bytes:
// difflib's SequenceMatcher(None, a, b, autojunk=False).ratio(), twice the bytes its matching blocks
// hold over both lines' length, or 1 for two empty lines. With no junk, its blocks are the longest
// match, the first of a tie in a and then in b, and the blocks of the parts before and after it.
func droppedLike(a, b []byte) float64 {
	a, b = a[:min(len(a), droppedLikeBytes)], b[:min(len(b), droppedLikeBytes)]
	total := len(a) + len(b)
	if total == 0 {
		return 1.0
	}
	var at [256][]int // each byte's places in b, in order: difflib's b2j
	for j, c := range b {
		at[c] = append(at[c], j)
	}
	type part struct{ alo, ahi, blo, bhi int }
	matched, parts := 0, []part{{0, len(a), 0, len(b)}}
	for len(parts) > 0 {
		p := parts[len(parts)-1]
		parts = parts[:len(parts)-1]
		i, j, k := droppedLongest(a, b, &at, p.alo, p.ahi, p.blo, p.bhi)
		if k == 0 {
			continue
		}
		matched += k
		if p.alo < i && p.blo < j {
			parts = append(parts, part{p.alo, i, p.blo, j})
		}
		if i+k < p.ahi && j+k < p.bhi {
			parts = append(parts, part{i + k, p.ahi, j + k, p.bhi})
		}
	}
	return 2.0 * float64(matched) / float64(total)
}

// droppedLongest is difflib's find_longest_match with no junk: the start in a and in b and the length
// of the longest run a[alo:ahi] and b[blo:bhi] share, the first found of a tie, as runs are read by
// where they end in a and then in b. With no run it is alo, blo and 0.
func droppedLongest(a, b []byte, at *[256][]int, alo, ahi, blo, bhi int) (int, int, int) {
	besti, bestj, best := alo, blo, 0
	prev, cur := make([]int, len(b)+1), make([]int, len(b)+1) // [j+1]: the run that ends at b[j]
	var prevSet, curSet []int
	for i := alo; i < ahi; i++ {
		curSet = curSet[:0]
		for _, j := range at[a[i]] {
			if j < blo {
				continue
			}
			if j >= bhi {
				break
			}
			k := prev[j] + 1
			cur[j+1] = k
			curSet = append(curSet, j+1)
			if k > best {
				besti, bestj, best = i-k+1, j-k+1, k
			}
		}
		for _, x := range prevSet {
			prev[x] = 0
		}
		prev, cur, prevSet, curSet = cur, prev, curSet, prevSet
	}
	for besti > alo && bestj > blo && a[besti-1] == b[bestj-1] {
		besti, bestj, best = besti-1, bestj-1, best+1
	}
	for besti+best < ahi && bestj+best < bhi && a[besti+best] == b[bestj+best] {
		best++
	}
	return besti, bestj, best
}

// droppedMostLike is the line of lines most like line (droppedLike), the first of a tie, as Python's
// max with a key gives it. lines is never empty.
func droppedMostLike(lines [][]byte, line []byte) []byte {
	top, most := lines[0], droppedLike(lines[0], line)
	for _, l := range lines[1:] {
		if like := droppedLike(l, line); like > most {
			top, most = l, like
		}
	}
	return top
}

// droppedCountIn is how many of lines equal line, as Python's list.count gives it.
func droppedCountIn(lines [][]byte, line []byte) int {
	n := 0
	for _, l := range lines {
		if bytes.Equal(l, line) {
			n++
		}
	}
	return n
}

// droppedRebased is what text becomes when the edit that turned old into new is made at the same
// place in it (the Python's rebased). old is lead + cut + tail and new lead + put + tail, lead and tail
// the most the two share at each end. text must be lead + mid + tail, so it is old with only the part
// the edit changed changed. Where mid starts with cut, cut there is swapped for put, and where it ends
// with cut, cut there is, so an empty cut gives two lines. It is nil where text does not start with
// lead and end with tail.
func droppedRebased(old, new, text []byte) [][]byte {
	start := droppedShared(old, new)
	end := droppedSharedEnd(old[start:], new[start:])
	lead, cut, put, tail := old[:start], old[start:len(old)-end], new[start:len(new)-end], old[len(old)-end:]
	if len(lead)+len(tail) > len(text) || !bytes.HasPrefix(text, lead) || !bytes.HasSuffix(text, tail) {
		return nil
	}
	mid := text[len(lead) : len(text)-len(tail)]
	var out [][]byte
	if bytes.HasPrefix(mid, cut) {
		out = append(out, slices.Concat(lead, put, mid[len(cut):], tail))
	}
	if bytes.HasSuffix(mid, cut) {
		out = append(out, slices.Concat(lead, mid[:len(mid)-len(cut)], put, tail))
	}
	return out
}

// droppedShared is how many leading bytes a and b share (the Python's common).
func droppedShared(a, b []byte) int {
	n := 0
	for n < min(len(a), len(b)) && a[n] == b[n] {
		n++
	}
	return n
}

// droppedSharedEnd is how many trailing bytes a and b share, the Python's common of the two reversed.
func droppedSharedEnd(a, b []byte) int {
	n := 0
	for n < min(len(a), len(b)) && a[len(a)-1-n] == b[len(b)-1-n] {
		n++
	}
	return n
}

// droppedPair is one edit a hunk of the PR's own commits made: a line old it removed, made into a line
// new it added. As a map key its bytes are strings, never decoded.
type droppedPair struct {
	old, new string
}

// droppedOwnHunk is one hunk of the PR's own commits in one file (one of the Python's Edits.hunks):
// the commit, each edit it made (old, new), in its added lines' order, the copies of each old it cut
// with a line paired to them (one removed copy edited into two lines stands for one dropped line), the
// lines it added and the lines it removed.
type droppedOwnHunk struct {
	commit string
	pairs  []droppedPair
	cuts   *droppedCounts
	put    [][]byte
	gone   [][]byte
}

// droppedMade is what the hunks of the commits one side holds made (Edits.made): each edit's copies
// that still stand, and each old line's.
type droppedMade struct {
	pairs map[droppedPair]int
	cuts  map[string]int
}

// droppedEdits is the edits the PR's own commits made in one file (the Python's Edits): its hunks,
// newest first, what dropped lines have spent of each edit (usedPair) and of each old line (usedOld),
// and made's answer per side.
type droppedEdits struct {
	git      droppedGit
	hunks    []droppedOwnHunk
	usedPair map[droppedPair]int
	usedOld  map[string]int
	sides    map[string]*droppedMade
}

// droppedEditsOf is a file's edits with no hunks yet, read through g.
func droppedEditsOf(g droppedGit) *droppedEdits {
	return &droppedEdits{git: g, usedPair: map[droppedPair]int{}, usedOld: map[string]int{}, sides: map[string]*droppedMade{}}
}

// every is each edit the hunks made, once, in the hunks' order: the Python's dict.fromkeys over them.
func (e *droppedEdits) every() []droppedPair {
	var out []droppedPair
	seen := map[droppedPair]bool{}
	for _, h := range e.hunks {
		for _, p := range h.pairs {
			if !seen[p] {
				seen[p] = true
				out = append(out, p)
			}
		}
	}
	return out
}

// droppedCopy is one copy of an old line a hunk cut, with the new lines paired to it that still stand.
type droppedCopy struct {
	old  []byte
	outs *droppedCounts
}

// standing reports whether one of c's new lines still stands: the Python's +outs is not empty.
func (c *droppedCopy) standing() bool {
	for _, line := range c.outs.held() {
		if c.outs.of(line) > 0 {
			return true
		}
	}
	return false
}

// end takes every new line off c, as the Python's Counter.clear does.
func (c *droppedCopy) end() { c.outs = droppedCount(nil) }

// made is what the hunks of the commits side holds made (the Python's Edits.made), before what
// dropped lines spent: each edit and each old line counted over the copies those edits cut that still
// stand, read a commit at a time, oldest first, each commit's hunks in their order. A copy is an old
// line a hunk cut, with the new lines paired to it; it stands while one of them does. A later commit
// that removes such a new line ends the copy whose old line that commit adds back (each added line
// matched once), else leaves it standing where that commit only moved the line (tag v0.35.0's rule: a
// hunk that adds nothing removed it, and one that removes nothing added it back, each line matched
// once), else takes it, where copies of more than one old line hold it, from the first copy of each, as
// which went is not known, else from the first copy. A commit's added line that matched no copy so ends
// a standing copy of it, its own or an earlier one's. So an edit a later commit reverted, edited again,
// deleted or undid counts for nothing, nor does one made after the merge.
func (e *droppedEdits) made(side string) (*droppedMade, error) {
	if got, ok := e.sides[side]; ok {
		return got, nil
	}
	var commits []string // in the hunks' order, newest first
	per := map[string][]droppedOwnHunk{}
	for _, h := range e.hunks {
		if _, seen := per[h.commit]; !seen {
			commits = append(commits, h.commit)
		}
		per[h.commit] = append(per[h.commit], h)
	}
	var copies []*droppedCopy // oldest first
	for i := len(commits) - 1; i >= 0; i-- {
		on, err := e.git.ancestor(commits[i], side)
		if err != nil {
			return nil, err
		}
		if !on {
			continue
		}
		hunks := per[commits[i]]
		adds := droppedAddsOf(hunks)
		for _, h := range hunks {
			for _, line := range h.gone {
				adds.retire(copies, line, len(h.put) == 0)
			}
		}
		for _, h := range hunks {
			for _, old := range h.cuts.held() { // n copies of old, its new lines dealt among them in turn
				n := h.cuts.of(old)
				var outs []string
				for _, p := range h.pairs {
					if p.old == string(old) {
						outs = append(outs, p.new)
					}
				}
				for k := 0; k < n; k++ {
					c := &droppedCopy{old: old, outs: droppedCount(nil)}
					for j := k; j < len(outs); j += n {
						c.outs.add([]byte(outs[j]), 1)
					}
					copies = append(copies, c)
				}
			}
		}
		for _, line := range adds.back.held() { // an old line added back, not yet matched, ends a copy of it
			for t := adds.back.of(line); t > 0; t-- {
				at := slices.IndexFunc(copies, func(c *droppedCopy) bool { return bytes.Equal(c.old, line) && c.standing() })
				if at < 0 {
					break
				}
				copies[at].end()
			}
		}
	}
	m := &droppedMade{pairs: map[droppedPair]int{}, cuts: map[string]int{}}
	for _, c := range copies {
		if !c.standing() {
			continue
		}
		m.cuts[string(c.old)]++
		for _, line := range c.outs.held() {
			if k := c.outs.of(line); k > 0 {
				m.pairs[droppedPair{old: string(c.old), new: string(line)}] += k
			}
		}
	}
	e.sides[side] = m
	return m, nil
}

// droppedAdds is what one commit's hunks added, as made reads its removed lines: back, its added lines
// not yet matched to an edit it undid; moves, the lines added by its hunks that remove nothing, which a
// line removed by a hunk that adds nothing can be a move to. A hunk that both removes and adds may have
// edited the line, so it moves none.
type droppedAdds struct {
	back, moves *droppedCounts
}

// droppedAddsOf is what hunks, one commit's, added.
func droppedAddsOf(hunks []droppedOwnHunk) *droppedAdds {
	a := &droppedAdds{back: droppedCount(nil), moves: droppedCount(nil)}
	for _, h := range hunks {
		for _, line := range h.put {
			a.back.add(line, 1)
			if len(h.gone) == 0 {
				a.moves.add(line, 1)
			}
		}
	}
	return a
}

// retire is what the commit's removed line does to the copies before it (made). It ends the first copy
// that holds it whose old line the commit adds back, using up that added line. Else, where a hunk that
// adds nothing (pure) removed it and the commit adds it back in a hunk that removes nothing, the commit
// only moved it: the copies keep it, and the move uses up that added line. Else it takes the line from
// the first copy of each old line that holds it.
func (a *droppedAdds) retire(copies []*droppedCopy, line []byte, pure bool) {
	var held []*droppedCopy // an earlier edit's new line, removed
	for _, c := range copies {
		if c.outs.of(line) > 0 {
			held = append(held, c)
		}
	}
	for _, c := range held {
		if a.back.of(c.old) > 0 { // the copy whose old line this commit adds back: it ends
			a.back.add(c.old, -1)
			c.end()
			return
		}
	}
	if len(held) > 0 && pure && a.moves.of(line) > 0 && a.back.of(line) > 0 { // moved: the edit stands
		a.moves.add(line, -1)
		a.back.add(line, -1)
		return
	}
	seen := map[string]bool{} // copies of different lines held it: which went is not known
	for _, c := range held {
		if !seen[string(c.old)] {
			seen[string(c.old)] = true
			c.outs.add(line, -1)
		}
	}
}

// droppedOwn reads the PR's own commits, base..head, for droppedExtended.
type droppedOwn struct {
	git        droppedGit
	base, head string
}

// droppedOwnFound is one hunk of the PR's own commits as edits reads it: the commit's place in
// rev-list's order and the file.
type droppedOwnFound struct {
	at   int
	file string
	hunk droppedOwnHunk
}

// edits is the Python's own_edits: per file of files, the head's names for them, the edits the hunks
// of the PR's own commits (`git log --no-merges <base>..<head>`, its merges of the base left out) made.
// Each line a hunk added is paired with the line of those it removed most like it (droppedMostLike),
// under the commit's name for the file; a hunk past droppedOwnHunkLines on either side pairs nothing,
// and every hunk's added and removed lines are kept, for made. The PR's merges (the first-parent ones in
// <base>..<head>, against their first parent) add their hunks too, pairing nothing, so a line a merge
// removed or added back retires an edit as an own commit's would, and no merge makes one. Hunks go in
// `git rev-list --topo-order` order, newest first, a commit's hunks in their order.
func (o *droppedOwn) edits(files [][]byte) (map[string]*droppedEdits, error) {
	list := o.git.run("rev-list", "--topo-order", "--end-of-options", o.base+".."+o.head, "--")
	if list.code != 0 {
		return nil, droppedStopf("cannot list the PR's commits in %s..%s: %s",
			droppedArgText(o.base), droppedArgText(o.head), list.errLine)
	}
	order := map[string]int{}
	for n, sha := range strings.Fields(string(list.stdout)) {
		order[sha] = n
	}
	var found []droppedOwnFound
	for _, which := range []string{droppedNoMerges, droppedMerges} {
		got, err := o.read(which, files, order)
		if err != nil {
			return nil, err
		}
		found = append(found, got...)
	}
	slices.SortStableFunc(found, func(x, y droppedOwnFound) int { return cmp.Compare(x.at, y.at) })
	edits := map[string]*droppedEdits{}
	for _, f := range found {
		e := edits[f.file]
		if e == nil {
			e = droppedEditsOf(o.git)
			edits[f.file] = e
		}
		e.hunks = append(e.hunks, f.hunk)
	}
	return edits, nil
}

// read is one pass of edits: the hunks of the PR's commits that which picks, in git log's order, each
// with its commit's place in order (past every place where order lacks it).
func (o *droppedOwn) read(which string, files [][]byte, order map[string]int) ([]droppedOwnFound, error) {
	args := []string{"--literal-pathspecs", "log", which, "-p", "-M", "-U0", "--inter-hunk-context=0", "--format=%x00%H",
		"--no-color", "--no-ext-diff", "--no-textconv", "--src-prefix=a/", "--dst-prefix=b/"}
	if which == droppedMerges {
		args = append(args, "--first-parent", "--diff-merges=first-parent")
	}
	args = append(args, "--end-of-options", o.base+".."+o.head, "--")
	for _, f := range files {
		args = append(args, string(f))
	}
	log := o.git.run(args...)
	if log.code != 0 {
		return nil, droppedStopf("cannot read the PR's own commits in %s..%s: %s",
			droppedArgText(o.base), droppedArgText(o.head), log.errLine)
	}
	var found []droppedOwnFound
	for _, commit := range bytes.Split(log.stdout, []byte{droppedCommitSep})[1:] { // each commit's SHA on its first line, then its diff
		first, diff, _ := bytes.Cut(commit, []byte("\n"))
		sha := strings.TrimSpace(string(first))
		changes, err := droppedHunks(diff)
		if err != nil {
			return nil, err
		}
		at, ok := order[sha]
		if !ok {
			at = len(order)
		}
		for _, c := range changes {
			if !c.hasFile {
				continue
			}
			found = append(found, droppedOwnFound{at: at, file: string(c.file), hunk: droppedOwnHunkOf(sha, c, which == droppedNoMerges)})
		}
	}
	return found, nil
}

// droppedOwnHunkOf is hunk c of commit sha: where pairing, it has cut lines and neither side is past
// droppedOwnHunkLines, each added line paired with the removed line most like it, and the copies each
// paired old line stands for, no more than the hunk cut.
func droppedOwnHunkOf(sha string, c droppedChange, pairing bool) droppedOwnHunk {
	h := droppedOwnHunk{commit: sha, cuts: droppedCount(nil), put: c.put, gone: c.cut}
	if pairing && len(c.cut) > 0 && len(c.cut) <= droppedOwnHunkLines && len(c.put) <= droppedOwnHunkLines {
		for _, n := range c.put {
			h.pairs = append(h.pairs, droppedPair{old: string(droppedMostLike(c.cut, n)), new: string(n)})
		}
	}
	olds := droppedCount(nil)
	for _, p := range h.pairs {
		olds.add([]byte(p.old), 1)
	}
	for _, old := range olds.held() {
		h.cuts.add(old, min(droppedCountIn(c.cut, old), olds.of(old)))
	}
	return h
}

// droppedOrigin is what a dropped line's own edits need of the merge that printed it (the Python's
// origin): whether the merge base of the merge's parents lacks the line, the PR side's copies of the
// file's lines, that merge base's and the base side's, and the PR side. edits and edited read the base
// side's change to the file, only when an edit needs them.
type droppedOrigin struct {
	scan              *droppedScan
	path, after, text []byte
	fresh             bool
	side, root, base  *droppedCounts
	pr                string
}

// edits is the Python's base_edits for the line: the lines it replaced in the base side's change.
func (o *droppedOrigin) edits() (map[string]bool, error) {
	return o.scan.baseEdits(o.path, o.after, o.text)
}

// edited is the Python's base_edited for old: how many of its copies the base side's change edited.
func (o *droppedOrigin) edited(old []byte) (int, error) {
	return o.scan.baseEdited(o.path, o.after, old)
}

// droppedEditAt is a key of baseEdits' and baseEdited's caches: a file and one of its lines.
type droppedEditAt struct {
	file droppedFile
	line string
}

// baseEdits is the lines text replaced in the base side's change to the file (the Python's
// base_edits): per hunk that added it, the line of those the hunk removed most like it
// (droppedMostLike), from baseHunks.
func (s *droppedScan) baseEdits(path, after, text []byte) (map[string]bool, error) {
	key := droppedEditAt{file: droppedFileOf(path, after), line: string(text)}
	if got, ok := s.replaced[key]; ok {
		return got, nil
	}
	hunks, err := s.baseHunks(path, after)
	if err != nil {
		return nil, err
	}
	got := map[string]bool{}
	for _, h := range hunks {
		if droppedCountIn(h.put, text) > 0 {
			got[string(droppedMostLike(h.cut, text))] = true
		}
	}
	s.replaced[key] = got
	return got, nil
}

// baseEdited is how many copies of line old the base side's change to the file edited (the Python's
// base_edited): per hunk (baseHunks) that removed it, as many of its copies there as the hunk's added
// lines that are most like it, not those it deleted outright.
func (s *droppedScan) baseEdited(path, after, old []byte) (int, error) {
	key := droppedEditAt{file: droppedFileOf(path, after), line: string(old)}
	if got, ok := s.edited[key]; ok {
		return got, nil
	}
	hunks, err := s.baseHunks(path, after)
	if err != nil {
		return 0, err
	}
	got := 0
	for _, h := range hunks {
		copies := droppedCountIn(h.cut, old)
		if copies == 0 {
			continue
		}
		like := 0
		for _, n := range h.put {
			if bytes.Equal(droppedMostLike(h.cut, n), old) {
				like++
			}
		}
		got += min(copies, like)
	}
	s.edited[key] = got
	return got, nil
}

// baseHunks is each hunk of `git diff` of the file at the merge base of the merge's parents and at the
// base side, each read under its own name for it (named), with lines on both sides and no more than
// droppedOwnHunkLines on either (the Python's base_hunks); none where either commit has no such file.
func (s *droppedScan) baseHunks(path, after []byte) ([]droppedChange, error) {
	key := droppedFileOf(path, after)
	if got, ok := s.baseDiffs[key]; ok {
		return got, nil
	}
	var from []byte
	if s.hasMB {
		name, _, err := s.named(s.mb, path, after)
		if err != nil {
			return nil, err
		}
		from = name
	}
	into, _, err := s.named(s.sides.base, path, after)
	if err != nil {
		return nil, err
	}
	var got []droppedChange
	if from != nil && into != nil {
		d := s.git.run("diff", "-U0", "--inter-hunk-context=0", "--no-color", "--no-ext-diff", "--no-textconv",
			"--src-prefix=a/", "--dst-prefix=b/", s.mb+":"+string(from), s.sides.base+":"+string(into))
		if d.code != 0 {
			return nil, droppedStopf("cannot read the base side's change to %s for merge %s: %s",
				path, droppedShort(s.merge), d.errLine)
		}
		changes, err := droppedHunks(d.stdout)
		if err != nil {
			return nil, err
		}
		for _, c := range changes {
			if len(c.cut) > 0 && len(c.put) > 0 && len(c.cut) <= droppedOwnHunkLines && len(c.put) <= droppedOwnHunkLines {
				got = append(got, c)
			}
		}
	}
	s.baseDiffs[key] = got
	return got, nil
}

// droppedSortedNames is the head's names for the files of left's entries that the head has, each once,
// in byte order, as the Python's sorted set of them.
func droppedSortedNames(left []droppedEntry) [][]byte {
	seen := map[string]bool{}
	var names []string
	for _, e := range left {
		if e.file.headHas && !seen[e.file.name] {
			seen[e.file.name] = true
			names = append(names, e.file.name)
		}
	}
	sort.Strings(names)
	out := make([][]byte, len(names))
	for i, n := range names {
		out[i] = []byte(n)
	}
	return out
}
