package merge

// This file holds the counting rules of the dropped-lines check, ported from the Python helper it
// replaced: the ordered multiset of a file's lines that the Python's Counter is there, owed, missing,
// extends and extended. Each py:<n> below is a line of that helper, bin/lib's dropped_lines, as tag
// v0.32.0 has it. dropped.go's check runs them.

import (
	"bytes"
	"slices"
)

// The extends rule's two numbers (py:88-91).
const (
	// droppedExtendedWords is the fewest words a printed line needs for a longer head line to clear
	// it: a `}` or an `exit 1` is in many lines a PR writes for itself (`} else {`, `|| exit 1`).
	droppedExtendedWords = 3
	// droppedExtendedShare is the share of a head line's words that a printed line's words must be
	// more than for that head line to clear it, so the head line is the printed one with words added.
	droppedExtendedShare = 0.5
)

// droppedCounts is an ordered multiset of a file's lines: Python's Counter as the helper uses
// it. Each line keeps the place its first copy was added at, and a line it does not hold has no
// copies. It keeps the slices it is given and never writes to them. No count goes below 0, so
// Counter's handling of negative counts never applies.
//
// A nil *droppedCounts is a file the commit does not have (the Python's None). Its reads give no
// lines and no copies, as the Python's `got or Counter()` does.
type droppedCounts struct {
	lines  [][]byte       // each line held, in the order its first copy was added
	copies map[string]int // each held line's copies, keyed by the line's bytes as they are, never decoded
}

// droppedCount counts lines as Counter(blob.split(b"\n")) does (py:242): one entry per
// distinct line, in the order its first copy comes.
func droppedCount(lines [][]byte) *droppedCounts {
	c := &droppedCounts{copies: map[string]int{}}
	for _, line := range lines {
		c.add(line, 1)
	}
	return c
}

// add gives line n more copies, placing it last when c did not hold it.
func (c *droppedCounts) add(line []byte, n int) {
	key := string(line)
	if _, held := c.copies[key]; !held {
		c.lines = append(c.lines, line)
	}
	c.copies[key] += n
}

// held is the lines c holds, in its order, a line taken down to no copies included, as iterating a
// Counter gives them.
func (c *droppedCounts) held() [][]byte {
	if c == nil {
		return nil
	}
	return c.lines
}

// has reports whether c holds line, even with no copies left, as Python's `line in counter` does.
func (c *droppedCounts) has(line []byte) bool {
	if c == nil {
		return false
	}
	_, held := c.copies[string(line)]
	return held
}

// of is line's copies in c: 0 for a line c does not hold, as counter[line] gives.
func (c *droppedCounts) of(line []byte) int {
	if c == nil {
		return 0
	}
	return c.copies[string(line)]
}

// union is c | o, as `base |= got` and `top |= c` take it (py:291-292,319-320): each
// line's larger count, c's lines in c's order and then o's new ones in o's order, and only lines with
// a copy.
func (c *droppedCounts) union(o *droppedCounts) *droppedCounts {
	out := droppedCount(nil)
	for _, line := range c.held() {
		if n := max(c.of(line), o.of(line)); n > 0 {
			out.add(line, n)
		}
	}
	for _, line := range o.held() {
		if n := o.of(line); !c.has(line) && n > 0 {
			out.add(line, n)
		}
	}
	return out
}

// minus is c - o, as spare takes it (py:294): c's lines in c's order, each with its
// copies less o's, and only those with a copy left.
func (c *droppedCounts) minus(o *droppedCounts) *droppedCounts {
	out := droppedCount(nil)
	for _, line := range c.held() {
		if n := c.of(line) - o.of(line); n > 0 {
			out.add(line, n)
		}
	}
	return out
}

// clone is Counter(c) (py:385): every line c holds, in its order, with its copies.
func (c *droppedCounts) clone() *droppedCounts {
	out := droppedCount(nil)
	for _, line := range c.held() {
		out.add(line, c.of(line))
	}
	return out
}

// drop takes line out of c, its place too, as counter.pop(line, None) does (py:387).
func (c *droppedCounts) drop(line []byte) {
	if !c.has(line) {
		return
	}
	delete(c.copies, string(line))
	c.lines = slices.DeleteFunc(c.lines, func(held []byte) bool { return bytes.Equal(held, line) })
}

// take takes one copy of line, which c holds with a copy left; the line keeps its place
// (py:396).
func (c *droppedCounts) take(line []byte) {
	c.copies[string(line)]--
}

// extending is the first line of c, in c's order, with a copy left that extends text, and whether
// there is one (py:391-392). There is none for a text of fewer than
// droppedExtendedWords words.
func (c *droppedCounts) extending(text []byte) ([]byte, bool) {
	if len(droppedWords(text)) < droppedExtendedWords {
		return nil, false
	}
	for _, line := range c.held() {
		if c.of(line) > 0 && droppedExtends(text, line) {
			return line, true
		}
	}
	return nil, false
}

// droppedOwed is the copies of a line that a merge of two sides keeps, from the base side's copies
// (base), the PR side's (side) and their merge base's (root) (py:214-219). It is the
// sum less the merge base's. For a line new to the file that both sides added, such as a squash and
// its own commit, it is the larger side's instead. With the line in the merge base, a new copy on
// each side can be two additions, so the sum stands, less twice: the copies both sides added through
// one change, a merged parent's commit on the PR side and its squash on the base side, which are one
// addition each. twice counts for no more than either side added since the merge base, so the merge
// still owes at least each side's copies.
func droppedOwed(base, side, root, twice int) int {
	if root == 0 && base > 0 && side > 0 {
		return max(base, side)
	}
	return base + side - root - max(0, min(twice, base-root, side-root))
}

// droppedHeadFile is the file part of an entry's head key (py:306): the head's own name
// for the file, or, where the head has the file under no name, the merge's name for it. The two
// kinds never match, even with the same name.
type droppedHeadFile struct {
	headHas bool   // name is the head's own name for the file
	name    string // the name's bytes as they are; a string so the file can key a map
}

// droppedHeadKey is an entry's head key (py:306): its head file and its text.
type droppedHeadKey struct {
	file droppedHeadFile
	text string // the line's bytes as they are
}

// droppedEntry is one copy of a line that a merge printed, as scan returns it
// (py:353): its head file and text, the copies the head owes and holds, the head
// file's spare lines and the line it prints.
type droppedEntry struct {
	file droppedHeadFile
	text []byte // the dropped line
	// need is the copies of text the head owes the merge. It is read only while bounded.
	need int
	// unbounded: there is no bound, as the merge base of base and head has no such file
	// (py:305).
	unbounded bool
	held      int            // the copies of text the head's file holds
	spare     *droppedCounts // the head file's lines beyond the most that base or that merge base holds
	line      string         // `<merge sha7> <file>: <text>`, as it prints
	origin    *droppedOrigin // what the PR's own edits need of the merge that printed it; nil: none stand for it
}

// key is e's head key.
func (e droppedEntry) key() droppedHeadKey {
	return droppedHeadKey{file: e.file, text: string(e.text)}
}

// droppedOwing is what the head owes one head key, the most any merge owes it: a count of copies, or
// no bound.
type droppedOwing struct {
	copies    int
	unbounded bool
}

// droppedMissing is the entries of found, one per printed copy in merge order, that the head has not
// put back (py:355-368). Per head key, it keeps as many as the head holds fewer copies
// than the most any merge owes. Those are the newest merges' entries, since a commit that puts a line
// back comes after the merge that dropped it, and they stay in merge order, oldest first. Under no
// bound it keeps every entry of the key. Where entries of one key hold different counts, the last
// one's counts, as the Python's dict takes it.
func droppedMissing(found []droppedEntry) []droppedEntry {
	owe := map[droppedHeadKey]droppedOwing{}
	for _, e := range found {
		k := e.key()
		o, seen := owe[k]
		if !seen {
			o.copies = e.need
		}
		o.copies = max(o.copies, e.need)
		o.unbounded = o.unbounded || e.unbounded
		owe[k] = o
	}
	short := map[droppedHeadKey]int{}
	for _, e := range found {
		k := e.key()
		short[k] = owe[k].copies - e.held
	}
	var left []droppedEntry
	for i := len(found) - 1; i >= 0; i-- {
		k := found[i].key()
		if owe[k].unbounded {
			left = append(left, found[i])
			continue
		}
		if short[k] > 0 {
			short[k]--
			left = append(left, found[i])
		}
	}
	slices.Reverse(left)
	return left
}

// droppedSpace reports whether r is one of the bytes Python's bytes.split() with no argument splits
// on: ASCII whitespace alone (space, tab, newline, vertical tab, form feed and carriage return). A
// non-ASCII space such as U+00A0 joins two words, where bytes.Fields would split them.
func droppedSpace(r rune) bool {
	switch r {
	case ' ', '\t', '\n', '\v', '\f', '\r':
		return true
	}
	return false
}

// droppedWords is line's words, as bytes.split() gives them. FieldsFunc reads runes, but no byte of a
// multi-byte or invalid sequence reads as an ASCII rune, so the split is the same on any bytes.
func droppedWords(line []byte) [][]byte {
	return bytes.FieldsFunc(line, droppedSpace)
}

// droppedExtends reports whether head is text with words added or its spacing changed
// (py:370-377): head's words hold every word of text in the same order, and text's
// words are more than droppedExtendedShare of head's.
func droppedExtends(text, head []byte) bool {
	wanted, words := droppedWords(text), droppedWords(head)
	if float64(len(wanted)) <= droppedExtendedShare*float64(len(words)) {
		return false
	}
	rest := words
	for _, word := range wanted {
		at := slices.IndexFunc(rest, func(w []byte) bool { return bytes.Equal(w, word) })
		if at < 0 {
			return false
		}
		rest = rest[at+1:]
	}
	return true
}

// droppedExtended is the entries of left, missing's entries of found, that no line the head added
// extends or holds as the PR's own edit (py:379-397, and the own edits of tag v0.34.0's
// extended), in left's order, and then those it cleared, for droppedOwnCut. Each head file has one pool: the spare lines of the first entry of
// found in that file, less every text an entry of found has, so a dropped line's own copies never
// stand for another. In left's order, an entry of droppedExtendedWords words or more takes one copy
// of the first line of its pool, in the pool's order, with a copy left that extends it, and does not
// print. Where the head has the entry's file and own reads the PR's commits, it then spends the first
// edit of the PR's own (own.edits, read once, in the hunks' order) that can stand for it (ours) and
// that, made in it (droppedRebased), gives that line or a line it extends. With no line that extends
// it, it takes instead the first line of its pool that such an edit, made in it, gives, and spends
// that edit. A nil own, or an entry with no origin, has no own edits. It does not change found's spare
// lines. The error is a stop, or where the Python raises, from reading the PR's commits.
func droppedExtended(left, found []droppedEntry, own *droppedOwn) (kept, cleared []droppedEntry, err error) {
	pools := map[droppedHeadFile]*droppedCounts{}
	for _, e := range found {
		if _, made := pools[e.file]; !made {
			pools[e.file] = e.spare.clone()
		}
	}
	for _, e := range found {
		pools[e.file].drop(e.text)
	}
	x := &droppedSpend{spent: map[droppedFileLine]int{}, shared: map[droppedFileLine]int{}, itself: map[droppedFileLine]int{}}
	var edits map[string]*droppedEdits // own.edits of the head files left, read once a line needs them
	for _, e := range left {
		pool := pools[e.file]
		head, ok := pool.extending(e.text)
		if own != nil && e.origin != nil && e.file.headHas && len(droppedWords(e.text)) >= droppedExtendedWords {
			if edits == nil {
				got, err := own.edits(droppedSortedNames(left))
				if err != nil {
					return nil, nil, err
				}
				edits = got
			}
			if made := edits[e.file.name]; made != nil {
				h, done, err := x.edit(made, e, pool, head, ok)
				if err != nil {
					return nil, nil, err
				}
				head, ok = h, done
			}
		}
		if !ok {
			kept = append(kept, e)
			continue
		}
		pool.take(head)
		cleared = append(cleared, e)
	}
	return kept, cleared, nil
}

// droppedFileLine is one line of one head file, by the head's name for it: a key of droppedSpend's.
type droppedFileLine struct {
	file, line string
}

// droppedSpend is what the dropped lines droppedExtended cleared have spent of the PR's own edits, per
// head file and line: spent, per edit's new line, the dropped lines edits that made it stood for;
// shared, per edit's old line, the dropped lines other than it that its edits stood for; itself, per
// dropped line, the copies of it that edits of it stood for.
type droppedSpend struct {
	spent, shared, itself map[droppedFileLine]int
}

// edit is the head line that clears e and whether one does, after the PR's own edits in its file
// (made): with a line of the pool that extends e (head, ok), the first edit that can stand for e and
// that, made in e, gives head or a line head extends, which leaves head as it is; with none, the first
// edit that can stand for e and the first line of those it gives, made in e, that the pool holds a copy
// of. An edit used up there is spent: on its edit and its old line, its new line, and its old line or
// e's own copies.
func (x *droppedSpend) edit(made *droppedEdits, e droppedEntry, pool *droppedCounts, head []byte, ok bool) ([]byte, bool, error) {
	name := e.file.name
	for _, p := range made.every() {
		yes, err := x.ours(name, made, p, e.text, e.origin)
		if err != nil {
			return nil, false, err
		}
		if !yes {
			continue
		}
		var got []byte
		found := false // not got == nil: an edit can make an empty line, which slices.Concat gives as nil
		for _, r := range droppedRebased([]byte(p.old), []byte(p.new), e.text) {
			if ok && (bytes.Equal(r, head) || droppedExtends(r, head)) {
				got, found = head, true
				break
			}
			if !ok && pool.of(r) > 0 {
				got, found = r, true
				break
			}
		}
		if !found {
			continue
		}
		made.usedPair[p]++
		made.usedOld[p.old]++
		x.spent[droppedFileLine{file: name, line: p.new}]++
		if p.old == string(e.text) {
			x.itself[droppedFileLine{file: name, line: p.old}]++
		} else {
			x.shared[droppedFileLine{file: name, line: p.old}]++
		}
		return got, true, nil
	}
	return head, ok, nil
}

// ours reports whether edit p of the PR's own, in file name, can stand for dropped line text, given its
// origin (the Python's ours). Commits the merge's PR side holds made the edit and some of it is unspent
// (made), so an edit made after the merge counts for nothing, and that side holds more copies of the
// edit's new line, beyond those its merge base has, than edits that made it have stood for, so no later
// commit of the PR's own undid the edit before the merge. Then either text is the line the edit changed,
// the merge base of the merge's parents had no copy of it, and the PR side holds fewer copies of it than
// the base side by more than edits of it already stood for; or the copies of the edit's old line each
// side edited (the PR's no more than the copies the merge base had that the PR side no longer holds) are
// more than that merge base's copies, by more than dropped lines other than it that edits of it stood
// for, and the base side's hunk that added text removed that old line, so the base changed it into text.
func (x *droppedSpend) ours(name string, made *droppedEdits, p droppedPair, text []byte, o *droppedOrigin) (bool, error) {
	m, err := made.made(o.pr)
	if err != nil {
		return false, err
	}
	old, new := []byte(p.old), []byte(p.new)
	if m.pairs[p]-made.usedPair[p] <= 0 || m.cuts[p.old]-made.usedOld[p.old] <= 0 ||
		x.spent[droppedFileLine{file: name, line: p.new}] >= o.side.of(new)-o.root.of(new) {
		return false, nil
	}
	if bytes.Equal(old, text) {
		return o.fresh && o.base.of(text)-o.side.of(text) > x.itself[droppedFileLine{file: name, line: p.old}], nil
	}
	edited, err := o.edited(old)
	if err != nil {
		return false, err
	}
	both := min(m.cuts[p.old], o.root.of(old)-o.side.of(old)) + edited - o.root.of(old)
	if both <= x.shared[droppedFileLine{file: name, line: p.old}] {
		return false, nil
	}
	replaced, err := o.edits()
	if err != nil {
		return false, err
	}
	return replaced[p.old], nil
}
