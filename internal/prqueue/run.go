package prqueue

// run.go holds the run's memory: what one wait --lead run keeps from one heads pass to the next.
// bash keeps it in four variables (bin/lib/lifecycle.sh: LEAD_REPOS, LEAD_PRS_FAILS, LEAD_BASE_OF
// and LEAD_BASE_FAILS), so an entry reads them from stdin and prints them back after its own output.
// Nothing is written under the project, and a run whose bash starts with the four empty, such as a
// _fix-main run, starts with an empty memory.

import (
	"bytes"
	"errors"
	"fmt"
	"io"
)

// RunSep is the byte between the memory's values on stdin, and before each value on stdout. No
// value holds it: each is names, owner/repos, branch names and counts, which never hold a control
// character.
const RunSep = '\x1e'

// runValues is how many values the memory holds.
const runValues = 4

// ErrMemoryShape is a memory on stdin that is not four values split by RunSep, or one Write cannot
// print back whole because a value holds RunSep.
var ErrMemoryShape = errors.New("prqueue: the run's memory is not four values split by the 0x1e byte")

// Memory is the run's memory, each value in the line format bash keeps it in, byte for byte.
type Memory struct {
	Repos     string // LEAD_REPOS: `<name> <owner/repo>\n` per repo the run resolved (Nwo)
	PRsFails  string // LEAD_PRS_FAILS: `<name> <n>` lines, the passes in a row a repo's open PRs could not be read
	BaseOf    string // LEAD_BASE_OF: `<owner/repo> <base>\n` per repo the run resolved the base of
	BaseFails string // LEAD_BASE_FAILS: `<what>\t<n>` lines, the passes in a row a base could not be read
}

// ReadMemory reads the memory from r: the four values in Memory's order, split by RunSep, as
// `printf '%s\x1e%s\x1e%s\x1e%s'` gives them. An empty memory is three RunSep bytes and nothing
// else. Any other count of values is ErrMemoryShape.
func ReadMemory(r io.Reader) (Memory, error) {
	b, err := io.ReadAll(r)
	if err != nil {
		return Memory{}, fmt.Errorf("prqueue: reading the run's memory: %w", err)
	}
	v := bytes.Split(b, []byte{RunSep})
	if len(v) != runValues {
		return Memory{}, fmt.Errorf("%w: %d values", ErrMemoryShape, len(v))
	}
	return Memory{Repos: string(v[0]), PRsFails: string(v[1]), BaseOf: string(v[2]), BaseFails: string(v[3])}, nil
}

// Write prints out, the entry's own output, then RunSep before each of the memory's four values.
// bash takes the memory from the end, the last four values, so out may hold RunSep itself (a gh
// answer can, through a \u001e in its JSON). BaseFails comes last and never ends in a newline, so a
// $( ) that strips trailing newlines keeps it whole. A value that holds RunSep is ErrMemoryShape,
// and nothing is printed.
func (m Memory) Write(w io.Writer, out []byte) error {
	vals := [runValues]string{m.Repos, m.PRsFails, m.BaseOf, m.BaseFails}
	b := append([]byte(nil), out...)
	for _, v := range vals {
		if bytes.IndexByte([]byte(v), RunSep) >= 0 {
			return fmt.Errorf("%w: a value holds the byte", ErrMemoryShape)
		}
		b = append(append(b, RunSep), v...)
	}
	_, err := w.Write(b)
	return err
}
