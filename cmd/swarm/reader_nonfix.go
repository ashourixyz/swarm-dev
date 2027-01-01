package main

import (
	"context"
	"errors"
	"io"
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/listfile"
	"github.com/redscaresu/swarm-dev/internal/merge"
	"github.com/redscaresu/swarm-dev/internal/release"
)

// The patch gate's forms' names.
const (
	readerNonfixChange = "non-fix-change"
	readerNonfixFixes  = "release-fixes"
	readerNonfixPort   = "port-unlisted"
)

// How many arguments each form takes after the release head: <owner/repo> <from> <ref>, <tag> <base>,
// and <owner/repo> <n> <head> <base> <branch>.
const (
	readerNonfixChangeArgs = 3
	readerNonfixFixesArgs  = 2
	readerNonfixPortArgs   = 5
)

// readerNonfixExitFailed is a form's exit code when the gate cannot answer and its last line is
// `failed: <why>`, as release_changes and release_fixes exited.
const readerNonfixExitFailed = 1

func init() {
	registerReader(readerNonfixChange, readerForm{run: readerNonfixChangeForm})
	registerReader(readerNonfixFixes, readerForm{run: readerNonfixFixesForm})
	registerReader(readerNonfixPort, readerForm{run: readerNonfixPortForm})
}

// readerNonfixChangeForm is `_reader non-fix-change <release head> <owner/repo> <from> <ref> --
// <excludes>`, which no bash runs since merge --release's check moved to Go (reader_release.go): the
// patch gate (release.Deps.NonFixChange) over <from>..<ref> in <owner/repo>, as release.ReleaseChanges
// gives it. It prints one line per change that is no fix, none when every change is a fix, and exits
// 0. When the gate cannot answer, its last line is `failed: <why>` and it exits 1. It reads the gate's
// cache and writes an answer there, under the gh cache's folder, and writes nothing else. A release
// head that does not read, or another number of arguments, exits exitUsage with one line on stderr
// and nothing on stdout.
func readerNonfixChangeForm(c *call) int {
	d, args, err := releaseDeps(c)
	if err != nil {
		return c.die(exitUsage, "_reader "+readerNonfixChange+": "+err.Error())
	}
	if len(args) != readerNonfixChangeArgs {
		return c.die(exitUsage, "_reader "+readerNonfixChange+" takes <owner/repo> <from> <ref> after the release head, and was given "+readerNonfixArgs(args))
	}
	lines, ok := release.ReleaseChanges(d.NonFixChange, args[0], args[1], args[2])
	return readerNonfixPrint(c, readerNonfixChange, lines, ok)
}

// readerNonfixFixesForm is `_reader release-fixes <release head> <tag> <base> -- <excludes>`, which
// bash's release_fixes (bin/lib/board.sh) ran through release_reader for next's release arm: the
// patch gate over <tag's commit>..origin/<base> in the repo the project's origin names, as
// release.Deps.ReleaseFixes gives it, with its short-lived memo. The commit is origin's for the tag
// (release.Deps.OriginTag), as next's release arm walks from it; when origin gives none on
// origin/<base>, the form fails with a failed: line naming why. It prints and exits as
// non-fix-change does. Beside the gate's cache it writes .swarm/origin-repo and .swarm/release-memo,
// where .swarm/ is there.
func readerNonfixFixesForm(c *call) int {
	d, args, err := releaseDeps(c)
	if err != nil {
		return c.die(exitUsage, "_reader "+readerNonfixFixes+": "+err.Error())
	}
	if len(args) != readerNonfixFixesArgs {
		return c.die(exitUsage, "_reader "+readerNonfixFixes+" takes <tag> <base> after the release head, and was given "+readerNonfixArgs(args))
	}
	tag, err := d.OriginTag(args[0], args[1])
	if err != nil {
		return readerNonfixPrint(c, readerNonfixFixes, []string{readerStageFailed + err.Error()}, false)
	}
	lines, ok := d.ReleaseFixes(d.NonFixChange, tag, args[1])
	return readerNonfixPrint(c, readerNonfixFixes, lines, ok)
}

// readerNonfixPortForm is `_reader port-unlisted <release head> <owner/repo> <n> <head> <base> <branch>
// -- <excludes>`, which bash's port_unlisted (bin/lib/merge.sh) runs before a story PR merges: the patch
// gate's rule that a port: true story's touches list each tests/ file its PR changes
// (release.Deps.PortUnlisted), over PR <n>'s head and origin's <base>, fetched into refs of this run's
// own and dropped again (merge.PRFetch). It prints nothing and exits 0 when every file is listed, when
// the rule does not cover the PR, and for a repo that is not this plugin's own, which fetches nothing. It
// prints one line, merge's refusal, and exits 0 when a file is not. When a read fails, its line is
// `failed: <why>` and it exits 1. A TERM, HUP or INT drops the refs and exits 128 plus its number
// (refsStopped). A release head that does not read, or wrong arguments, exits exitUsage with one line on
// stderr and nothing on stdout.
func readerNonfixPortForm(c *call) int {
	d, args, err := releaseDeps(c)
	if err != nil {
		return c.die(exitUsage, "_reader "+readerNonfixPort+": "+err.Error())
	}
	if len(args) != readerNonfixPortArgs || !prFetchNumber(args[1]) {
		return c.die(exitUsage, "_reader "+readerNonfixPort+" takes <owner/repo> <n> <head> <base> <branch> after the release head, and was given "+readerNonfixArgs(args))
	}
	if !d.Own(args[0]) {
		return 0
	}
	wait, err := strconv.Atoi(droppedCmdEnv(droppedCmdMovedEnv, droppedCmdMovedDefault))
	if err != nil {
		return c.die(exitUsage, "_reader "+readerNonfixPort+": "+droppedCmdMovedEnv+" must be a whole number of seconds")
	}
	return refsStopped(func(stop context.Context) int {
		line, err := readerNonfixPortLine(c, d, args, wait, stop)
		switch {
		case stop.Err() != nil:
			return 1 // refsStopped gives the signal's code
		case err != nil:
			return readerNonfixPrint(c, readerNonfixPort, []string{readerStageFailed + droppedBreaks.Replace(err.Error())}, false)
		case line == "":
			return 0
		}
		return readerNonfixPrint(c, readerNonfixPort, []string{line}, true)
	})
}

// readerNonfixPortLine is port-unlisted's refusal for args, its form's own arguments, "" for none. The
// rule runs in the project, as the release gate does, so both read a touches entry's repo alike: a project
// whose origin is not the PR's repo is an error. Its git runs under stop, and the refs are dropped
// whatever it answers.
func readerNonfixPortLine(c *call, d release.Deps, args []string, wait int, stop context.Context) (string, error) {
	n, into, branch := args[1], args[3], args[4] // outcome-scan: ok the form's own arguments, no file
	o, deps := droppedCmdOpts(c, wait), droppedCmdDeps(c, prFetchRepo, waitGithubHost(c, prFetchHost), stop).Fetch
	deps.RepoDir = func(string) (string, error) { return d.ProjectDir, nil }
	got, err := merge.PRFetch(deps, merge.PRFetchArgs{Who: readerNonfixPort, Repo: args[0], N: n, Head: args[2], Base: into,
		ID: o.ID, Fetch: o.Fetch, FetchSpec: o.FetchSpec, Moved: wait})
	if err != nil {
		return "", errors.New(strings.TrimPrefix(err.Error(), readerNonfixPort+": "))
	}
	defer merge.DropRefs(deps.Drop, got.Dir, got.Ref)
	d.Repo = deps.Repo
	story, paths, err := d.PortUnlisted(branch, got.Tip, args[2], listfile.Is)
	if err != nil || len(paths) == 0 {
		return "", err
	}
	return "#" + n + " changes " + strings.Join(paths, ", ") + ", not in " + story + "'s touches on " + into +
		", so merge --release would refuse the next patch: add each to the story's touches in a board PR, merge " + into +
		" into the PR's branch, and run swarm.sh merge again", nil
}

// readerNonfixPrint prints lines, each with a LF, and gives 0 when ok, else readerNonfixExitFailed. A
// stdout that fails to take them dies with exit 1.
func readerNonfixPrint(c *call, form string, lines []string, ok bool) int {
	var b strings.Builder
	for _, l := range lines {
		b.WriteString(l)
		b.WriteByte('\n')
	}
	if _, err := io.WriteString(c.stdout, b.String()); err != nil {
		return c.die(1, "_reader "+form+": cannot print: "+err.Error())
	}
	if !ok {
		return readerNonfixExitFailed
	}
	return 0
}

// readerNonfixArgs is how a refusal names the arguments it was given: their count, then each one
// quoted, so an empty argument shows; "none" for none.
func readerNonfixArgs(args []string) string {
	if len(args) == 0 {
		return "none"
	}
	q := make([]string, len(args))
	for i, a := range args {
		q[i] = strconv.Quote(a)
	}
	return strconv.Itoa(len(args)) + ": " + strings.Join(q, " ")
}
