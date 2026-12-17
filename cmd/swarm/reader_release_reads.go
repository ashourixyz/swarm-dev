package main

// reader_release_reads.go is three reads merge --release makes, as _reader forms that bash's wrappers in
// bin/lib/merge.sh run through release_reader: release-base (release_base), release-queue-empty
// (release_queue_empty) and release-parent (release_parent). Their rules are internal/release's Base,
// QueueEmpty and Parent. Each form follows release_reader's failed-line protocol: a refusal is a last
// `failed: <text>` line on stdout and exit 1.

import (
	"context"

	"github.com/redscaresu/swarm-dev/internal/base"
	"github.com/redscaresu/swarm-dev/internal/release"
)

// The forms' names.
const (
	readerReleaseReadsBase   = "release-base"
	readerReleaseReadsQueue  = "release-queue-empty"
	readerReleaseReadsParent = "release-parent"
)

// How many arguments each form takes after the release head: <base>; <owner/repo> <base> <pr>
// <command>; and <owner/repo> <merge commit> <base> <checked>.
const (
	readerReleaseReadsBaseArgs   = 1
	readerReleaseReadsQueueArgs  = 4
	readerReleaseReadsParentArgs = 4
)

func init() {
	registerReader(readerReleaseReadsBase, readerForm{run: readerReleaseReadsBaseForm})
	registerReader(readerReleaseReadsQueue, readerForm{run: readerReleaseReadsQueueForm})
	registerReader(readerReleaseReadsParent, readerForm{run: readerReleaseReadsParentForm})
}

// readerReleaseReadsBaseForm is `_reader release-base <release head> <base> -- <excludes>`: it fetches
// origin's <base> into origin/<base> in the project and prints that commit (release.Deps.Base). When
// git cannot fetch or read it, it prints a failed: line and exits 1.
func readerReleaseReadsBaseForm(c *call) int {
	d, args, ok := readerReleaseReadsDeps(c, readerReleaseReadsBase, readerReleaseReadsBaseArgs, "<base>")
	if !ok {
		return exitUsage
	}
	commit, fetched := d.Base(args[0], readerReleaseReadsFetch(c, d.ProjectDir))
	if !fetched {
		return readerNonfixPrint(c, readerReleaseReadsBase, []string{readerStageFailed + "cannot fetch origin/" + args[0] + " or read its commit"}, false)
	}
	return readerNonfixPrint(c, readerReleaseReadsBase, []string{commit}, true)
}

// readerReleaseReadsQueueForm is `_reader release-queue-empty <release head> <owner/repo> <base> <pr>
// <command> -- <excludes>`: merge --release's read of <base>'s merge queue (release.Deps.QueueEmpty). It
// prints nothing and exits 0 when the queue holds no PR but <pr>; else its failed: line is the
// refusal bash hands merge_fail, and it exits 1.
func readerReleaseReadsQueueForm(c *call) int {
	d, args, ok := readerReleaseReadsDeps(c, readerReleaseReadsQueue, readerReleaseReadsQueueArgs, "<owner/repo> <base> <pr> <command>")
	if !ok {
		return exitUsage
	}
	if err := d.QueueEmpty(args[0], args[1], args[2], args[3]); err != nil {
		return readerNonfixPrint(c, readerReleaseReadsQueue, []string{readerStageFailed + err.Error()}, false)
	}
	return 0
}

// readerReleaseReadsParentForm is `_reader release-parent <release head> <owner/repo> <merge commit>
// <base> <checked> -- <excludes>`: whether the merge commit's first parent is <checked>, the base the
// release check read (release.Deps.Parent). It prints nothing and exits 0 when it is; else its failed:
// line names why, which bash logs as unchecked and prints as a warning, and it exits 1.
func readerReleaseReadsParentForm(c *call) int {
	d, args, ok := readerReleaseReadsDeps(c, readerReleaseReadsParent, readerReleaseReadsParentArgs, "<owner/repo> <merge commit> <base> <checked>")
	if !ok {
		return exitUsage
	}
	why := d.Parent(release.ParentIn{Repo: args[0], Merge: args[1], Base: args[2], Checked: args[3],
		Fetch: readerReleaseReadsFetch(c, d.ProjectDir)})
	if why != "" {
		return readerNonfixPrint(c, readerReleaseReadsParent, []string{readerStageFailed + why}, false)
	}
	return 0
}

// readerReleaseReadsDeps is releaseDeps for form, with want arguments after the release head, named by
// usage. A head that does not read, or another number of arguments, prints one line on stderr and
// nothing on stdout, and ok is false: the form then exits exitUsage.
func readerReleaseReadsDeps(c *call, form string, want int, usage string) (d release.Deps, args []string, ok bool) {
	d, args, err := releaseDeps(c)
	if err != nil {
		c.die(exitUsage, "_reader "+form+": "+err.Error())
		return d, nil, false
	}
	if len(args) != want {
		c.die(exitUsage, "_reader "+form+" takes "+usage+" after the release head, and was given "+readerNonfixArgs(args))
		return d, nil, false
	}
	return d, args, true
}

// readerReleaseReadsFetch is fetch_branch for dir, as the _fetch-branch entry runs it (refs.go): one
// fetch of origin's branch, true when it fetched. Each fetch catches TERM, HUP and INT while it runs, so
// a signal kills its git's group and the fetch reads as failed, as a fetch_branch the signal ended did.
func readerReleaseReadsFetch(c *call, dir string) func(string) bool {
	return func(branch string) bool {
		return refsStopped(func(stop context.Context) int {
			return base.Refs{Repo: refsRepo(stop), Dir: dir}.FetchBranch(branch, refsReads(c, stop))
		}) == base.FetchOK
	}
}
