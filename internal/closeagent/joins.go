package closeagent

// This file holds the two contracts the close's wiring builds to: Panes, what a close reads of herdr
// and Claude Code and closes there, and Builds, the rules that decide and clear a build. Each field has
// the signature of its rule, so closeagent imports none of the packages that hold them.

// ShutResult is what Shut did with a name's pane: closed it, kept it open (herdr could not close it,
// bash's CLOSE_PANE_KEPT alone) or refused it (bash's CLOSE_REFUSED, whose refusal said why on stderr).
type ShutResult int

// The three ShutResults.
const (
	ShutClosed ShutResult = iota
	ShutKept
	ShutRefused
)

// Panes is made for one close, with all (close --all) bound in and one read of herdr's and Claude
// Code's lists behind all three, so a conductor's Busy and its Shut read them once.
//
// Shut is shut_agent: close what was opened for the name (close_panes), then archive its session log
// and remove its ZDOTDIR unless the pane was kept. Its error is a die of close_panes', the pane kept.
// Session is session_state's state of the name in Claude Code's list. Herdr is the name's agent_status
// in herdr's list, and whether herdr gave a list. Missing is why the last Shut had nothing to close, ""
// when it had: that Shut is ShutClosed all the same.
type Panes struct {
	Shut    func(name string) (ShutResult, error)
	Session func(name string) string
	Herdr   func(name string) (status string, listed bool)
	Missing func() string
}

// FailedResult is what Failed found: no failed build for the close to end, a failed build, or a PR on
// story/<slug> that merged or is merging (bash's BUILD_MERGING).
type FailedResult int

// The three FailedResults.
const (
	FailedNone FailedResult = iota
	FailedBuild
	FailedMerging
)

// Builds is the rules that decide and clear a story's build.
//
// Resolve is the story's repo dir (repo_dir over FMGone's repo:, so a story a pull took off the board
// is read from git's copy) and its worktree there (worktree_for). Its error's text is what repo_dir
// printed when the repo was not found.
//
// Failed is failed_build: with FailedBuild, gh's JSON list of the PRs on story/<slug>. drop is close
// --drop, which also takes a story in review or a held child while a PR on its branch is open.
//
// Impossible is impossible_refused: why `close <slug> impossible` cannot hand the story on, and true;
// false when it can.
//
// Unpushed is unpushed_work: what clearing the build would lose that origin does not have, and true;
// false when nothing would be lost.
//
// Clear is clear_build in the story's repo src and worktree wt: why is the comment's cause, prs is
// Failed's list, and with drop each step that worked is printed as dropped:.
type Builds struct {
	Resolve    func(slug string) (src, wt string, err error)
	Failed     func(slug string, drop bool) (prs string, found FailedResult)
	Impossible func(slug string) (why string, refused bool)
	Unpushed   func(src, wt, slug string) (lost string, kept bool)
	Clear      func(src, wt, slug, why, prs string, drop bool) error
}
