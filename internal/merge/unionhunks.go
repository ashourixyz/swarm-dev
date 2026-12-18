package merge

// union_hunks (bin/lib/merge.sh:953-970): how base_union resolves a list file's conflict hunks.
// Nothing runs it yet: union-switch's Union will, through UnionTree.

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// The awk's patterns: a hunk's open, base and close markers, each alone or followed by a space, and a
// line that starts like any conflict marker.
var (
	unionHunksOpen   = regexp.MustCompile(`^<<<<<<<( |$)`)
	unionHunksBase   = regexp.MustCompile(`^[|]{7}( |$)`)
	unionHunksClose  = regexp.MustCompile(`^>>>>>>>( |$)`)
	unionHunksMarker = regexp.MustCompile(`^(<{7}|[|]{7}|={7}|>{7})`)
)

// unionHunksSplit is the line between a hunk's base part and theirs, matched whole.
const unionHunksSplit = "======="

// unionHunksQuote is how many bytes of a base line the stop quotes, as substr($0, 1, 80) counts
// under mawk and BWK awk.
const unionHunksQuote = 80

// Where in a hunk the awk is: its part variable.
const (
	unionHunksOutside  = iota // no hunk
	unionHunksOurs            // after <<<<<<<
	unionHunksBasePart        // after |||||||
	unionHunksTheirs          // after =======
)

// unionHunksState is the awk's variables as it reads.
type unionHunksState struct {
	out, ours, theirs strings.Builder
	part, hunks       int
}

// UnionHunks is union_hunks: merged, a file git merged with diff3 conflict markers, given back with
// each conflict hunk resolved as our lines, then theirs, every line ending in a newline as awk's print
// ends it. It fails, saying why in the awk's words, unless merged holds at least one hunk, every hunk
// has a base part (after |||||||) and that part is empty, so both sides only added lines there and
// neither changed or deleted a line of the base, and no other line starts like a conflict marker.
func UnionHunks(merged string) (string, error) {
	var s unionHunksState
	nr := 0
	for line := range strings.Lines(merged) {
		nr++
		if err := s.step(strings.TrimSuffix(line, "\n"), nr); err != nil {
			return "", err
		}
	}
	if s.part != unionHunksOutside {
		return "", fmt.Errorf("conflict hunk %d does not end", s.hunks)
	}
	if s.hunks == 0 {
		return "", errors.New("no conflict hunk")
	}
	return s.out.String(), nil
}

// step reads line, the file's line nr, as the awk's rules do.
func (s *unionHunksState) step(line string, nr int) error {
	switch s.part {
	case unionHunksOutside:
		return s.outside(line, nr)
	case unionHunksOurs:
		if unionHunksBase.MatchString(line) {
			s.part = unionHunksBasePart
			return nil
		}
		if unionHunksMarker.MatchString(line) {
			return fmt.Errorf("conflict hunk %d has no base part, so what each side did there is unknown", s.hunks)
		}
		s.ours.WriteString(line + "\n")
	case unionHunksBasePart:
		if line != unionHunksSplit {
			// The quote is the raw bytes between quote marks, as the awk prints it, not Go's escaping.
			return fmt.Errorf("conflict hunk %d is not only added lines: a side changed or deleted the base line \"%s\"",
				s.hunks, unionHunksCut(line))
		}
		s.part = unionHunksTheirs
	default:
		return s.inTheirs(line, nr)
	}
	return nil
}

// outside reads a line outside any hunk: an open marker starts one, any other marker-like line stops.
func (s *unionHunksState) outside(line string, nr int) error {
	if unionHunksOpen.MatchString(line) {
		s.part = unionHunksOurs
		s.ours.Reset()
		s.theirs.Reset()
		s.hunks++
		return nil
	}
	if unionHunksMarker.MatchString(line) {
		return fmt.Errorf("line %d starts like a conflict marker outside a conflict hunk", nr)
	}
	s.out.WriteString(line + "\n")
	return nil
}

// inTheirs reads a line of a hunk's theirs part: the close marker writes ours then theirs.
func (s *unionHunksState) inTheirs(line string, nr int) error {
	if unionHunksClose.MatchString(line) {
		s.out.WriteString(s.ours.String() + s.theirs.String())
		s.part = unionHunksOutside
		return nil
	}
	if unionHunksMarker.MatchString(line) {
		return fmt.Errorf("conflict hunk %d has a stray conflict marker on line %d", s.hunks, nr)
	}
	s.theirs.WriteString(line + "\n")
	return nil
}

// unionHunksCut is line's first unionHunksQuote bytes, cut where a byte count cuts, as the awk's substr.
func unionHunksCut(line string) string {
	return line[:min(len(line), unionHunksQuote)]
}
