package main

// reader_release.go is merge --release's version check and base-move check as _reader forms, which
// bash's release_check and release_moved (bin/lib/merge.sh) run through release_reader --failed-line:
// release-check (internal/release's Check) and release-moved (Moved). Their rules are all in
// internal/release; this file wires base_for, fetch_branch and the grant's three board reads into them.
//
// The contract both forms keep with bash. On a pass a form prints its pass lines (Moved's line that
// origin/<base> moved, then the retro gate's), then three fixed last lines: RELEASE_BASE, RELEASE_TAG
// and RELEASE_VERSION, and exits 0. RELEASE_TAG is empty for a minor; it sits before RELEASE_VERSION,
// which never is, so a command substitution's strip of trailing newlines cannot drop it. On a refusal
// it prints the pass lines printed before it, then `failed: <refusal>`, the refusal's --release: off,
// and exits 1. bash puts --release: back, so a binary that crashes or is missing, which release_reader
// --failed-line gives as `failed: the swarm binary exited <n>`, refuses as `--release: the swarm binary
// exited <n>`, and the merge does not happen.

import (
	"context"
	"errors"
	"io"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/base"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/hld"
	"github.com/redscaresu/swarm-dev/internal/release"
)

// The forms' names.
const (
	readerReleaseCheck = "release-check"
	readerReleaseMoved = "release-moved"
)

// What each form takes after the release head: release-check's six arguments, and release-moved's
// three more, what release-check last set (RELEASE_BASE, RELEASE_VERSION and RELEASE_TAG).
const (
	readerReleaseCheckUsage = "<owner/repo> <base> <head> <pr> <target> <merge>"
	readerReleaseMovedUsage = readerReleaseCheckUsage + " <checked> <version> <tag>"
	readerReleaseCheckArgs  = 6
	readerReleaseMovedArgs  = 9
)

// readerReleaseHuman is the merge setting under which the grant is read too.
const readerReleaseHuman = "human"

// readerReleaseRefused starts each refusal Check and Moved give. The form leaves it off its failed:
// line, and bash's wrapper puts it back.
const readerReleaseRefused = "--release: "

// readerReleaseStatusKey is the front-matter key the grant's done stories' read takes.
const readerReleaseStatusKey = "status"

func init() {
	registerReader(readerReleaseCheck, readerForm{run: func(c *call) int {
		return readerReleaseRun(c, readerReleaseCheck, readerReleaseCheckUsage, readerReleaseCheckArgs)
	}})
	registerReader(readerReleaseMoved, readerForm{run: func(c *call) int {
		return readerReleaseRun(c, readerReleaseMoved, readerReleaseMovedUsage, readerReleaseMovedArgs)
	}})
}

// readerReleaseRun is `_reader release-check <release head> <owner/repo> <base> <head> <pr> <target>
// <merge> -- <excludes>` and `_reader release-moved <release head> <the same> <checked> <version> <tag>
// -- <excludes>`: release.Deps.Check, or Moved over what Check last gave, printed as the file's header
// says. <target> is MERGE_TARGET, which the refusals name, and <merge> CFG_merge. The PR's body is read
// inside (gh pr view), and the board's paths come from the frame (board_paths' lines). A release head
// that does not read, another number of arguments, or a frame with no board paths exits exitUsage with
// one line on stderr and nothing on stdout, which release_reader --failed-line turns into a refusal.
func readerReleaseRun(c *call, form, usage string, want int) int {
	d, args, err := releaseDeps(c)
	if err != nil {
		return c.die(exitUsage, "_reader "+form+": "+err.Error())
	}
	if len(args) != want {
		return c.die(exitUsage, "_reader "+form+" takes "+usage+" after the release head, and was given "+readerNonfixArgs(args))
	}
	paths, err := c.frame.boardPaths()
	if err != nil {
		return c.die(exitUsage, "_reader "+form+": "+err.Error())
	}
	in := readerReleaseIn(c, d.ProjectDir, args, paths)
	var out release.CheckOut
	if form == readerReleaseMoved {
		out, err = d.Moved(in, release.CheckOut{Base: args[6], Version: args[7], Tag: args[8]})
	} else {
		out, err = d.Check(in)
	}
	lines := append([]string{}, out.Lines...)
	if err != nil {
		lines = append(lines, readerStageFailed+strings.TrimPrefix(err.Error(), readerReleaseRefused))
	} else {
		lines = append(lines, out.Base, out.Tag, out.Version)
	}
	return readerNonfixPrint(c, form, lines, err == nil)
}

// readerReleaseIn is the CheckIn for args, the project at dir: base_for (readerReleaseBaseFor),
// fetch_branch (readerReleaseFetch) and the grant's board reads wired in.
func readerReleaseIn(c *call, dir string, args, paths []string) release.CheckIn {
	board := readerHLDReader(c)
	return release.CheckIn{
		Repo: args[0], Base: args[1], Head: args[2], PR: args[3], Target: args[4], Human: args[5] == readerReleaseHuman, // outcome-scan: ok the form's own arguments from release_reader, no events.tsv row
		BaseFor: func() (string, bool) { return readerReleaseBaseFor(c, dir) },
		Fetch:   readerReleaseFetch(c, dir),
		Grant: release.GrantIn{
			Status: func(view, file string) string { return readerReleaseStatus(c, view, file) },
			ItemHLD: func(item, epicsDir, hldDir string) string {
				h, err := hld.ItemHLD(board, item, epicsDir, hldDir)
				readerReleaseWarn(c, err)
				return h
			},
			Grants: func(file string) ([]string, bool) { return readerReleaseGrants(c, board, file) },
		},
		BoardPaths: paths,
	}
}

// readerReleaseBaseFor is base_for <dir> (base.Pick under the frame's base_branches): the project's
// base branch, and false when Pick fails, its line on stderr as base_for's die printed it. fetch's
// stdout is dropped, as fetch -q leaves it empty.
func readerReleaseBaseFor(c *call, dir string) (string, bool) {
	b, err := base.Pick(base.Input{Repo: git.Repo{}, Dir: dir, Branches: c.frame.setting(baseBranchesKey),
		Stdout: io.Discard, Stderr: c.stderr})
	if err != nil {
		_, _ = io.WriteString(c.stderr, "swarm: "+err.Error()+"\n")
		return "", false
	}
	return b, true
}

// readerReleaseFetch is fetch_branch for dir, as the _fetch-branch entry runs it (refs.go): one fetch
// of origin's branch, true when it fetched. Each fetch catches TERM, HUP and INT while it runs, so a
// signal kills its git's group and the fetch reads as failed, as a fetch_branch the signal ended did.
func readerReleaseFetch(c *call, dir string) func(string) bool {
	return func(branch string) bool {
		return refsStopped(func(stop context.Context) int {
			return base.Refs{Repo: refsRepo(stop), Dir: dir}.FetchBranch(branch, refsReads(c, stop))
		}) == base.FetchOK
	}
}

// readerReleaseStatus is `BOARD=<view> get_fm <file> status`, its trailing newlines off: with the
// board <view> (the view's copy of origin's board) and the frame's project, so the story's own state
// file under .swarm/board-state answers before its front matter. A read that fails is "".
func readerReleaseStatus(c *call, view, file string) string {
	r := frontmatter.Reader{Store: c.store, Board: view, ProjectDir: c.frame.project}
	out, _, err := r.GetFM(file, readerReleaseStatusKey)
	if err != nil {
		return ""
	}
	return strings.TrimRight(string(out), "\n")
}

// readerReleaseGrants is hld_grants <file> (hld.Grants over the frame's board): its grants, and false
// when its grants: dies, which goes on stderr as die prints it. A read that fails is no grants and
// true, its error on stderr.
func readerReleaseGrants(c *call, board frontmatter.Reader, file string) ([]string, bool) {
	g, err := hld.Grants(board, file)
	var die *hld.DieError
	if errors.As(err, &die) {
		_, _ = io.WriteString(c.stderr, "swarm: "+die.Msg+"\n")
		return nil, false
	}
	readerReleaseWarn(c, err)
	return g, true
}

// readerReleaseWarn puts each line of err, a read the form took as no value, on stderr after
// "swarm: ", as readerHLD does; nil puts nothing.
func readerReleaseWarn(c *call, err error) {
	if err == nil {
		return
	}
	for _, l := range strings.Split(err.Error(), "\n") {
		_, _ = io.WriteString(c.stderr, "swarm: "+l+"\n")
	}
}
