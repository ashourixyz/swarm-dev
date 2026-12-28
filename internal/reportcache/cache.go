// Package reportcache holds the rules of the binary's _report-read entry: a gh read that next makes
// once per repo (a repo's origin, its open PRs, the user's own open PRs), run so that its answer lands
// in the report cache (.swarm/report-cache) even when next's deadline cuts the read. The read runs in a
// detached copy of the binary, which the deadline's kill does not reach, and keeps its answer as a read
// that finished in time does. A read can be a chain, such as a repo's origin and then that repo's PR
// list, so the prefetch reads both in one round.
package reportcache

import (
	"errors"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	// FillFlag starts the detached form's arguments: `_report-read --fill <dir> <max-age> -- <reads>`.
	FillFlag = "--fill"
	// Separator ends the cache's own arguments, before the reads, as the poll cache's command form has it.
	Separator = "--"
	// Then joins two reads of one chain. next's prefetch (cmd/swarm/next_queued.go) writes it too.
	Then = "--then"
	// Answer is the word of a later read that the read before it's answer stands in for.
	Answer = "{}"
	// program is the one program a read may run, as the poll cache's command form runs only gh.
	program = "gh"
)

// Usage names _report-read's arguments.
const Usage = "_report-read takes <dir> <max-age seconds> -- gh <args...>, with " + Then + " gh <args...> after it for each read of a chain"

// ownerName is an answer a later read of a chain may take: one GitHub owner/name, as repo_name keeps one.
var ownerName = regexp.MustCompile(`^[A-Za-z0-9._-]+/[A-Za-z0-9._-]+$`)

// ErrUsage is Parse's error for arguments that do not have Usage's form.
var ErrUsage = errors.New("usage: " + Usage)

// Fill is what _report-read's arguments hold: the cache folder, the max age in whole seconds, and the
// reads of one chain, in order, each starting with gh.
type Fill struct {
	Dir    string
	MaxAge int
	Reads  [][]string
}

// Parse returns the Fill args hold: <dir> <max-age> -- gh <args...> [--then gh <args...>]... A dir that
// is empty, a max age that is not digits, a missing --, and a read that is empty or does not start
// with gh give ErrUsage.
func Parse(args []string) (Fill, error) {
	if len(args) < 4 || args[0] == "" || args[2] != Separator {
		return Fill{}, ErrUsage
	}
	age, err := strconv.Atoi(args[1])
	if err != nil || age < 0 || strings.TrimLeft(args[1], "0123456789") != "" {
		return Fill{}, ErrUsage
	}
	f := Fill{Dir: args[0], MaxAge: age}
	read := []string{}
	for _, w := range append(args[3:], Then) {
		if w != Then {
			read = append(read, w)
			continue
		}
		if len(read) == 0 || read[0] != program {
			return Fill{}, ErrUsage
		}
		f.Reads = append(f.Reads, read)
		read = []string{}
	}
	return f, nil
}

// Args is the poll cache's command form for read: <dir> <max-age> -- read.
func (f Fill) Args(read []string) []string {
	return append([]string{f.Dir, strconv.Itoa(f.MaxAge), Separator}, read...)
}

// Bound is the longest one read of the fill may run: its max age, or the report's deadline in
// seconds (reportSeconds) when that is longer. The cache dates an entry by when its read started, so an
// answer that came past the max age would be too old to keep; but the report that started the read may
// still be waiting for it, and never gets less than its own deadline. Both 0 give 0: no bound.
func (f Fill) Bound(reportSeconds int) time.Duration {
	return time.Duration(max(f.MaxAge, reportSeconds)) * time.Second
}

// Run runs the fill's reads in order through run, which gives a read's stdout and exit code, and
// returns the last read's. A read after the first has each Answer word replaced by the read before
// it's answer, which must be one owner/name line; the chain stops at a read that fails, and at an
// answer of another form, whose exit it returns as it is.
func (f Fill) Run(run func(argv []string) (string, int)) (string, int) {
	out, code := "", 0
	for i, read := range f.Reads {
		if i > 0 {
			answer := strings.TrimRight(out, "\n")
			if code != 0 || !ownerName.MatchString(answer) {
				return out, code
			}
			read = replaceAnswer(read, answer)
		}
		out, code = run(read)
	}
	return out, code
}

// replaceAnswer is read with each word that is Answer replaced by answer.
func replaceAnswer(read []string, answer string) []string {
	out := make([]string, len(read))
	for i, w := range read {
		out[i] = w
		if w == Answer {
			out[i] = answer
		}
	}
	return out
}
