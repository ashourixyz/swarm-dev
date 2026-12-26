package reconcile

// This file is reconcile's record of the board and release PRs that ended, .swarm/pr-ends.tsv: which
// branches to ask of, their part of Batch's graphql call (reads.go), and the write. internal/tidy/ends.go
// has the row's form, and tidy reads the file. The read is an aside: whatever fails in it leaves the file
// as it was and the rest of reconcile as it would have run.

import (
	"errors"
	"fmt"
	"io/fs"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/tidy"
)

// endsOpen is GitHub's state of a PR that has not ended.
const endsOpen = "OPEN"

// endsBranch is a branch that is asked: a board PR's or a release's, with no character that could end the
// query's string.
var endsBranch = regexp.MustCompile(`^(?:board/|release/v)[A-Za-z0-9._-]+$`)

// ReadAll is the one read of a reconcile: Reads and the ends to ask, through one Batch, and then the write
// of the ends. Its answer and its error are Batch's, or Reads' error.
func (d ReadsDeps) ReadAll() (PRStates, error) {
	d.nwos = map[string]string{}
	reads, err := d.Reads()
	if err != nil {
		return PRStates{}, err
	}
	ends := d.endsReads()
	s, err := d.Batch(append(reads, ends...))
	if err == nil {
		d.endsWrite(s, endsAsked(ends))
	}
	return s, err
}

// endsReads is a read for each board/* or release/v* branch that a worktree right under the project's
// <repo>-wt/ is on, sorted by branch. With no such folder it runs no git. A list git could not give in time
// asks for none, and nor does a project gh cannot name.
func (d ReadsDeps) endsReads() []Read {
	dir := d.FM.ProjectDir
	wtdir := strings.TrimSuffix(d.WorktreeFor(dir, "x"), "/x")
	real, err := d.FM.Store.RealPath(wtdir)
	if err != nil {
		return nil
	}
	res, err := d.Repo.Run(iface.GitCall{Dir: dir, Bound: buildGitWait, Args: []string{"worktree", "list", "--porcelain"}})
	if err != nil || res.TimedOut || res.Code != 0 {
		d.warn(errors.New("reconcile: git could not list the worktrees of " + dir + ", so " + dir + tidy.EndsFile + " stays as it was"))
		return nil
	}
	branches := slices.DeleteFunc(tidy.TreeBranches(res.Stdout, wtdir, real), func(b string) bool { return !endsBranch.MatchString(b) })
	if len(branches) == 0 {
		return nil
	}
	nwo, err := d.nwo(dir)
	if err != nil || nwo == "" || nwo == readsNoName {
		return nil
	}
	slices.Sort(branches)
	var reads []Read
	for _, b := range slices.Compact(branches) {
		reads = append(reads, Read{nwo, ReadEnd, b})
	}
	return reads
}

// endsAsked is the branches of the ends among reads, in order: the i-th is asked under endsAlias(i).
func endsAsked(reads []Read) []string {
	var branches []string
	for _, r := range reads {
		if r.Kind == ReadEnd {
			branches = append(branches, r.Name)
		}
	}
	return branches
}

func endsAlias(i int) string { return "e" + strconv.Itoa(i) }

// endsField is the graphql field for the i-th end: the newest PR on branch, in any state.
func endsField(i int, branch string) string {
	return fmt.Sprintf(` %s: pullRequests(headRefName: "%s", first: 1, orderBy: {field: CREATED_AT, direction: DESC}) { nodes { url state headRefOid } }`, endsAlias(i), branch)
}

// endsRow is the newest PR of branch from its alias a, with no State when it has none. It is false when
// GitHub did not say: a null alias or list, or an ended PR whose row tidy could not read.
func endsRow(branch string, a *readsAlias) (tidy.End, bool) {
	if a == nil || a.Nodes == nil {
		return tidy.End{}, false
	}
	if len(a.Nodes) == 0 {
		return tidy.End{Branch: branch}, true
	}
	pr := a.Nodes[0]
	if pr.State == endsOpen {
		return tidy.End{Branch: branch, State: endsOpen}, true
	}
	e, ok := tidy.ParseEnd(strings.TrimSuffix(tidy.End{Branch: branch, State: pr.State, URL: pr.URL, Head: pr.Head}.Line(), "\n"))
	return e, ok && !e.Unreadable
}

// endsWrite writes the file whole, a row for each branch asked whose newest PR merged or closed. It leaves
// the file as it was when a branch got no answer or none was asked, and makes none that would hold no row.
func (d ReadsDeps) endsWrite(s PRStates, asked []string) {
	if len(asked) == 0 {
		return
	}
	rows := ""
	for _, branch := range asked {
		e, ok := s.ends[branch]
		if !ok {
			return
		}
		if e.State == tidy.EndMerged || e.State == tidy.EndClosed {
			rows += e.Line()
		}
	}
	file := d.FM.ProjectDir + tidy.EndsFile
	if _, err := d.FM.Store.Stat(file); rows == "" && errors.Is(err, fs.ErrNotExist) {
		return
	}
	if err := d.FM.Store.WriteAtomic(file, []byte(rows)); err != nil {
		d.warn(fmt.Errorf("reconcile: cannot write %s: %w", file, err))
	}
}
