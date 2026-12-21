package main

// stacked.go fills internal/stacked's Deps for status's Stacked section, as stacked_lines and
// stacked_child (bin/lib/merge.sh) made their reads under status_reads. It has no entry: status calls
// stackedDeps in process and hands the Deps to stacked.Lines.
//
// Every read keeps to the report's window. gh's PR list and git's fetch and ls-remote each get the time
// the window has left when they start, and one cut there, or due at or past the deadline, is named in
// the window's skip file, as report_read names it. git never prompts: each git run gets
// GIT_TERMINAL_PROMPT=0 and an ssh in batch mode, so a fetch that wants a password or a passphrase
// fails into a could-not-check line, where it would hang status. No read gets the caller's stdin, as
// stacked_lines fed each story </dev/null.

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/gh"
	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/base"
	"github.com/redscaresu/swarm-dev/internal/boardstate"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/graph"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/next"
	"github.com/redscaresu/swarm-dev/internal/reportwindow"
	"github.com/redscaresu/swarm-dev/internal/stacked"
)

// The board folder the stories are in, a story file's name after its slug, and the front-matter keys
// and statuses children reads, as stacked.Child reads them.
const (
	stackedStoriesDir = "stories"
	stackedStoryExt   = ".md"
	stackedStatusKey  = "status"
	stackedRepoKey    = "repo"
	stackedReady      = "ready"
	stackedBlocked    = "blocked"
)

// stackedPRRead is the name a cut gh pr list gets in the skip file: report_wrappers names a gh call
// `gh` and its first two arguments.
const stackedPRRead = "gh pr list"

// git's no-prompt env, as stacked_lines set it: no terminal prompt, and ssh in batch mode after the
// user's own ssh command (ssh when GIT_SSH_COMMAND is unset or empty).
const (
	stackedSSHEnv     = "GIT_SSH_COMMAND"
	stackedSSHDefault = "ssh"
	stackedSSHBatch   = " -o BatchMode=yes"
	stackedNoPrompt   = "GIT_TERMINAL_PROMPT=0"
)

// errStackedCut is a gh read the window cut, or never let start.
var errStackedCut = errors.New("cut at the report's deadline")

// stackedRepo is git with the no-prompt env added to every run: the fetch and ls-remote, the
// ancestry check and the base's pick alike, as stacked_lines' env reached every git stacked_child ran.
// Its git runs in a process group of its own, which a cut kills whole, ssh and all, as within killed
// status_reads' git; and under the call's context (status's signal catch), whose end kills it at once.
type stackedRepo struct {
	git.Repo
	env []string
}

// Run is git.Repo's Run with the no-prompt env before the call's own, so a call's own value wins.
func (r stackedRepo) Run(call iface.GitCall) (iface.GitResult, error) {
	call.Env = append(append([]string{}, r.env...), call.Env...)
	return r.Repo.Run(call)
}

// stackedWire is one Stacked section's reads: the call's frame and store, the report's window, the
// _next-reads runner the builder states go through, and what it has read once for the whole section.
type stackedWire struct {
	c      *call
	window reportwindow.Window
	run    nextArmsRunner
	herdr  bool
	repo   stackedRepo
	reader frontmatter.Reader

	stories     []string
	storiesRead bool
	rows        [][]string
	rowsRead    bool
	states      map[string]string
	statesRead  bool
}

// stackedDeps is internal/stacked's Deps for status's Stacked section under window, its builder states
// read through the _next-reads arm with herdr's agent list from the file agents names. The arm runs
// with no stdin, and only inside herdr (HERDR_ENV=1).
func stackedDeps(c *call, window reportwindow.Window, agents string) stacked.Deps {
	quiet := *c
	quiet.stdin = nil // exec gives a nil stdin /dev/null
	return stackedDepsWith(c, window, statusArmsRunner(&quiet, agents, window.End, window.SkipFile))
}

// stackedDepsWith is stackedDeps with the arm's runner given.
func stackedDepsWith(c *call, window reportwindow.Window, run nextArmsRunner) stacked.Deps {
	ssh := os.Getenv(stackedSSHEnv)
	if ssh == "" {
		ssh = stackedSSHDefault
	}
	w := &stackedWire{c: c, window: window, run: run, herdr: os.Getenv(nextEnvHerdr) == nextHerdrOn,
		repo:   stackedRepo{Repo: git.Repo{Group: true, Stop: c.ctx}, env: []string{stackedNoPrompt, stackedSSHEnv + "=" + ssh + stackedSSHBatch}},
		reader: frontmatter.Reader{Store: c.store, Board: c.frame.board, ProjectDir: c.frame.project}}
	return stacked.Deps{
		Stories:     w.storyFiles,
		Field:       w.field,
		HasStory:    w.hasStory,
		RepoDir:     w.repoDir,
		HasWorktree: w.hasWorktree,
		Parents:     w.parents,
		Herdr:       w.herdr,
		Builder:     w.builder,
		PRList:      w.prList,
		FetchBranch: w.fetchBranch,
		HasRef:      w.hasRef,
		RefIn:       w.refIn,
		Base:        w.base,
	}
}

// storyFiles is `board stories`, listed once for the section. A failed listing lists what it got, as
// board's glob does.
func (w *stackedWire) storyFiles() []string {
	if !w.storiesRead {
		w.storiesRead = true
		w.stories, _ = graph.BoardFiles(w.c.store, w.c.frame.board, stackedStoriesDir)
	}
	return w.stories
}

// field is `$(fm <story> <key>)`: the value with its trailing newlines cut, "" for none or a failed read.
func (w *stackedWire) field(story, key string) string {
	out, _, err := w.reader.FM(story, key)
	if err != nil {
		return ""
	}
	return strings.TrimRight(string(out), "\n")
}

// hasStory is `[[ -f <board>/stories/<slug>.md ]]`.
func (w *stackedWire) hasStory(slug string) bool {
	info, err := w.c.store.Stat(w.c.frame.board + "/" + stackedStoriesDir + "/" + slug + stackedStoryExt)
	return err == nil && info.Mode().IsRegular()
}

// repoDir is repo_dir under the frame's project and repos_dir.
func (w *stackedWire) repoDir(name string) (string, error) {
	return base.RepoDir(w.c.store, w.c.frame.project, w.c.frame.setting(reposDirKey), name)
}

// hasWorktree is `[[ -d $(worktree_for <dir> <child>) ]]`.
func (w *stackedWire) hasWorktree(dir, child string) bool {
	info, err := w.c.store.Stat(boardstate.WorktreeFor(dir, child))
	return err == nil && info.IsDir()
}

// parents is stacked_parents <child> <mode> over events.tsv's rows, read once for the section. A log
// that is missing or cannot be read has no rows, as the awk's 2>/dev/null || true gave none.
func (w *stackedWire) parents(child, mode string) string {
	if !w.rowsRead {
		w.rowsRead = true
		if w.c.frame.eventsLog != "" {
			if b, err := w.c.store.ReadFile(w.c.frame.eventsLog); err == nil {
				w.rows = next.FrontEventRows(b)
			}
		}
	}
	return stacked.Parents(w.rows, child, stacked.ParentsMode(mode))
}

// builder is builder_state for child. The first call reads every child's state in one run of the arm,
// for the children that reach this read (children); a child the arm did not answer, or a run
// that failed, is unknown, so no line claims its builder is gone.
func (w *stackedWire) builder(child string) string {
	if !w.statesRead {
		w.statesRead = true
		w.states = map[string]string{}
		slugs := w.children()
		if got, err := statusArmsBuilderState(w.run, slugs); err == nil {
			for i, s := range slugs {
				w.states[s] = got[i]
			}
		}
	}
	if s, ok := w.states[child]; ok {
		return s
	}
	return statusArmsUnknown
}

// children is the slugs stacked.Child reads the builder state of: each ready or blocked story with a
// repo folder, a worktree and parents merged in, in board order.
func (w *stackedWire) children() []string {
	var out []string
	for _, story := range w.storyFiles() {
		switch w.field(story, stackedStatusKey) {
		case stackedReady, stackedBlocked:
		default:
			continue
		}
		child := strings.TrimSuffix(filepath.Base(story), stackedStoryExt)
		dir, err := w.repoDir(w.field(story, stackedRepoKey))
		if err == nil && w.hasWorktree(dir, child) && w.parents(child, stacked.ModeOn) != "" {
			out = append(out, child)
		}
	}
	return out
}

// left is the time the window has left now, and whether a read may start.
func (w *stackedWire) left() (time.Duration, bool) { return w.window.Left(clock.Real()) }

// cut names read in the window's skip file. A skip file that cannot take the name only leaves it
// unnamed, as report_read's echo >> does.
func (w *stackedWire) cut(read string) { _ = w.window.Cut(w.c.store, read) }

// prList is `gh pr list --head story/<p> --state all --json state`, run in dir within the time the
// window has left: its stdout, or an error for a gh that failed, did not start or was cut.
func (w *stackedWire) prList(dir, p string) (string, error) {
	bound, ok := w.left()
	if !ok {
		w.cut(stackedPRRead)
		return "", errStackedCut
	}
	ctx, cancel := context.WithTimeout(w.c.readCtx(), bound)
	defer cancel()
	got := gh.Host{Dir: dir, Group: true}.Run(ctx, "pr", "list", "--head", "story/"+p, "--state", "all", "--json", "state")
	switch {
	case got.CutShort:
		w.cut(stackedPRRead)
		return "", errStackedCut
	case got.NoStart != nil:
		return "", got.NoStart
	case got.Exit != 0:
		return "", errors.New("gh pr list failed")
	}
	return string(got.Stdout), nil
}

// fetchBranch is fetch_branch in dir: each of its two reads gets the time the window has left when it
// starts, and a cut one is named in the skip file. A fetch that failed with a read cut or never
// started is RefCut, not RefNo, so a lack of time does not read as a branch that is not there.
func (w *stackedWire) fetchBranch(dir, branch string) int {
	cut := false
	reads := base.Reads{Bound: w.left, Cut: func(read string) { cut = true; w.cut(read) }}
	switch (base.Refs{Repo: w.repo, Dir: dir}).FetchBranch(branch, reads) {
	case base.FetchOK:
		return stacked.RefYes
	case base.FetchNoBranch:
		return stacked.RefOther
	}
	if cut {
		return stacked.RefCut
	}
	return stacked.RefNo
}

// hasRef is `git rev-parse --verify --quiet <ref>` in dir: a local read the window does not bound, as
// refIn's is.
func (w *stackedWire) hasRef(dir, ref string) bool {
	got, err := w.repo.Run(iface.GitCall{Dir: dir, Bound: base.RefReadWait,
		Args: []string{"rev-parse", "--verify", "--quiet", ref + "^{commit}"}})
	return err == nil && !got.TimedOut && got.Code == 0
}

// refIn is ref_in in dir, under RefReadWait: a local read the window does not bound, as status's git
// wrapper left merge-base to git.
func (w *stackedWire) refIn(dir, ref, branch string) int {
	switch (base.Refs{Repo: w.repo, Dir: dir}).RefIn(ref, branch, base.RefReadWait) {
	case base.RefInYes:
		return stacked.RefYes
	case base.RefInNo:
		return stacked.RefNo
	}
	return stacked.RefOther
}

// base is base_for dir under the frame's base_branches, its fetch and ls-remote within the window, as
// status's _base runs them. Its output is dropped, as `$(base_for <dir> 2>/dev/null)` kept only the
// branch.
func (w *stackedWire) base(dir string) (string, error) {
	return base.Pick(base.Input{Repo: w.repo, Dir: dir, Branches: w.c.frame.setting(baseBranchesKey),
		Stdout: io.Discard, Stderr: io.Discard,
		Report: &base.Report{Left: func() time.Duration { d, _ := w.left(); return d }, Cut: w.cut}})
}
