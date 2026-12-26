package tidy

// ends.go is .swarm/pr-ends.tsv: the newest PR of a board/* or release/v* branch the project has a
// worktree on, once that PR merged or closed. internal/reconcile/ends.go writes it, through End's Line
// and ParseEnd, and ReadEnds reads it, so both go by one form.

import (
	"errors"
	"io/fs"
	"regexp"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// EndsFile is where the rows are, after the project's folder.
const EndsFile = "/.swarm/pr-ends.tsv"

// The two states of a PR that ended, as GitHub names them.
const (
	EndMerged = "MERGED"
	EndClosed = "CLOSED"
)

// endFields is how many fields a row has: branch, state, url and head.
const endFields = 4

var (
	endBranch = regexp.MustCompile(`^(?:board/|release/v).`)
	endHead   = regexp.MustCompile(`^[0-9a-f]{40}$`)
)

// End is one row: the branch, and its newest PR's state, URL and head commit. An Unreadable one has its
// Branch alone: the file has a row for it that says nothing to act on.
type End struct {
	Branch, State, URL, Head string
	Unreadable               bool
}

// Line is the row as the file holds it, with its LF.
func (e End) Line() string {
	return strings.Join([]string{e.Branch, e.State, e.URL, e.Head}, "\t") + "\n"
}

// ParseEnd reads one line, less its LF. It is false for a line whose first field is no board/* or
// release/v* branch. A line for such a branch is Unreadable unless it has exactly four fields, a state
// MERGED or CLOSED and a head of 40 hex digits.
func ParseEnd(line string) (End, bool) {
	f := strings.Split(line, "\t")
	if !endBranch.MatchString(f[0]) {
		return End{}, false
	}
	if len(f) != endFields || f[1] != EndMerged && f[1] != EndClosed || !endHead.MatchString(f[3]) {
		return End{Branch: f[0], Unreadable: true}, true
	}
	return End{Branch: f[0], State: f[1], URL: f[2], Head: f[3]}, true
}

// ReadEnds is the rows of project's file, by branch: none when there is no file. A branch with two rows
// is Unreadable, as reconcile writes one. The error is for a file that is there and cannot be read.
func ReadEnds(st iface.Store, project string) (map[string]End, error) {
	data, err := st.ReadFile(project + EndsFile)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	ends := map[string]End{}
	for _, line := range tidyLines(string(data)) {
		e, ok := ParseEnd(line)
		if !ok {
			continue
		}
		if _, twice := ends[e.Branch]; twice {
			e = End{Branch: e.Branch, Unreadable: true}
		}
		ends[e.Branch] = e
	}
	return ends, nil
}
