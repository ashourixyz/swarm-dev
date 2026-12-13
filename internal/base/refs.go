package base

import (
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// RefReadWait is how long each of ref_in's and fetch_branch's git reads may take outside a report: the
// bound the binary's _ref-in and _fetch-branch entries (cmd/swarm/refs.go) give them, which bash's two
// functions run.
const RefReadWait = 60 * time.Second

// refsNotAncestor is the exit of merge-base --is-ancestor when the commit is not in the branch.
const refsNotAncestor = 1

// refsNoBranch is the exit of ls-remote --exit-code when origin answered and has no matching ref.
const refsNoBranch = 2

// What RefIn gives: the ref is in the branch, it is not, or git cannot tell.
const (
	RefInYes     = 0
	RefInNo      = 1
	RefInUnknown = 2
)

// What FetchBranch gives: fetched, failed for any reason, or origin answered and has no such branch.
const (
	FetchOK       = 0
	FetchFailed   = 1
	FetchNoBranch = 2
)

// Refs is the checkout ref_in and fetch_branch read: git -C Dir through Repo, with Env (KEY=value
// pairs) added to the process's own environment for every run.
type Refs struct {
	Repo iface.Repo
	Dir  string
	Env  []string
}

// Reads is the time FetchBranch's reads may take, asked once before each read, so a second read gets
// only what is left after the first. Bound gives that time, and false when none is left: the read then
// never starts. Cut, when set, gets the read's name (ReadFetch or ReadLsRemote, as report_read names
// it) for a read its bound cut, or that never started for want of time.
type Reads struct {
	Bound func() (time.Duration, bool)
	Cut   func(read string)
}

// RefIn is ref_in: RefInYes when ref's head is in branch, RefInNo when it is not, and RefInUnknown when
// git cannot tell. merge-base --is-ancestor runs under bound. Only its exit 0 or 1 is an answer: any
// other exit (128 for a missing ref), a kill (a Code below 0), a run bound cut, or a git that did not
// start is RefInUnknown, as bash reads any status over 1.
func (r Refs) RefIn(ref, branch string, bound time.Duration) int {
	got, err := r.Repo.Run(iface.GitCall{Dir: r.Dir, Env: r.Env, Bound: bound,
		Args: []string{"merge-base", "--is-ancestor", ref, branch}})
	switch {
	case err != nil || got.TimedOut:
		return RefInUnknown
	case got.Code == 0:
		return RefInYes
	case got.Code == refsNotAncestor:
		return RefInNo
	}
	return RefInUnknown
}

// FetchBranch is fetch_branch: it fetches origin's branch into origin/<branch> (fetchArgs), and gives
// FetchOK when the fetch exits 0. Otherwise it asks origin for the branch with ls-remote --exit-code,
// and gives FetchNoBranch when that exits 2 (origin answered, no such branch) and FetchFailed for
// anything else, a cut or a kill included. A read Reads gives no time never starts and is named to
// Cut; an ls-remote that never starts gives FetchFailed. Both reads' output is dropped: bash sent the
// fetch's stderr and ls-remote's stdout and stderr to /dev/null, and left the fetch's stdout, which
// fetch -q leaves empty.
func (r Refs) FetchBranch(branch string, reads Reads) int {
	if got, ok := r.refsRead(reads, ReadFetch, fetchArgs(branch)); ok && got.Code == 0 {
		return FetchOK
	}
	got, ok := r.refsRead(reads, ReadLsRemote, []string{"ls-remote", "--exit-code", "-q", "origin", headsPrefix + branch})
	if ok && got.Code == refsNoBranch {
		return FetchNoBranch
	}
	return FetchFailed
}

// refsRead runs one of FetchBranch's reads within the time reads.Bound gives it, naming it to
// reads.Cut when that time is none or runs out. ok is false when git did not run to its end: no time,
// a cut, or a git that did not start.
func (r Refs) refsRead(reads Reads, read string, args []string) (iface.GitResult, bool) {
	bound, left := reads.Bound()
	if !left || bound <= 0 {
		refsCut(reads, read)
		return iface.GitResult{}, false
	}
	got, err := r.Repo.Run(iface.GitCall{Dir: r.Dir, Env: r.Env, Bound: bound, Args: args})
	if err != nil {
		return got, false
	}
	if got.TimedOut {
		refsCut(reads, read)
		return got, false
	}
	return got, true
}

// refsCut names read to reads.Cut, when there is one.
func refsCut(reads Reads, read string) {
	if reads.Cut != nil {
		reads.Cut(read)
	}
}
