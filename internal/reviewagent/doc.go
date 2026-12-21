// Package reviewagent is review-agent's rules in Go, rule for rule from bin/lib/build.sh: the
// worktree and PR head check every form runs (AtHead, with its fast-forward and WordsFor), the pane
// checks (OwnPane), the moved head (Moved), --next (Next), --recheck (Recheck) and the start (Start,
// StartFailed). The review-agent entry (cmd/swarm) runs it, filling Deps' functions.
// review-agent-go wires it, filling Deps' functions.
//
// A refusal is a Refusal, whose text is bash's die message past "swarm: ": the caller prints it and
// exits 1, and main logs it, which internal/noagent's ReviewEvents reads, so the text stays bash's.
// Any other error is a step bash ran under set -e that failed (a write under .swarm/reviews).
package reviewagent

import (
	"context"
	"io"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// Deps is what the forms read and run. The functions are the rules this package does not own; the
// wiring fills them.
type Deps struct {
	Store iface.Store    // the board's story files and .swarm/reviews
	Host  iface.CodeHost // gh: the PR's head, and --recheck's base and file count
	Repo  iface.Repo     // git in the story's worktree
	// Project is PROJECT_DIR and Board the board folder, whose stories/<slug>.md is the story.
	Project, Board string
	// PaneID is HERDR_PANE_ID, "" when it is not set.
	PaneID string
	// RecheckSeconds is SWARM_RECHECK_CI_SECONDS, "" when it is not set (RecheckBound then).
	RecheckSeconds string
	Stderr         io.Writer // the fast-forward's line

	// RepoDir is repo_dir of the story's repo: field, its folder, or with ok false what it printed.
	RepoDir func(slug string) (dir string, ok bool)
	// BaseMerged is base_merged: sha is GitHub's merge of the base into the story's PR (events.tsv).
	BaseMerged func(slug, sha string) bool
	// Record is `_unreviewed record <slug> <origin URL> <PR URL> <undone>` (cmd/swarm/unreviewed.go),
	// run in process: what it printed and its exit.
	Record func(slug, origin, pr, undone string) (line string, rc int)
	// ReviewPane is agent_field of review-<slug>'s agent name, pane_id: its pane, "" when none.
	ReviewPane func(slug string) string
	// HerdrLists is `herdr agent list` exiting 0.
	HerdrLists func() bool
	// Rounds is review_rounds: the story's round and the round this build's review started at.
	Rounds func(slug string) (round, started int)
	// Base is base_for of the story's repo: its base branch, or ok false.
	Base func(src string) (base string, ok bool)
	// RoundLine is internal/brief's RoundLine (_rule round-line): the round's instruction.
	RoundLine func(round int) string
	// DroppedCmd is dropped_lines_cmd: the dropped-lines check of pr at head against base.
	DroppedCmd func(pr, head, base string) string
	// Pass is review_pass of head on file.
	Pass func(slug, head, file string) bool
	// Named is internal/review's RecheckNamed: "" and true when file's findings name each point, else why and false.
	Named func(file, worktree string, points []string) (why string, ok bool)
	// Hunks is internal/review's RecheckHunks: "" and true when old..head rewrites each point alone, else why and false.
	Hunks func(worktree, old, head string, points []string) (why string, ok bool)
	// Handled is the lines of file's ## Handled by the review agent that are not blank or none.
	Handled func(file string) string
	// CI is `ci_gate head <repo> <head> <base> <number> <changed>` under ctx: its stdout and stderr
	// together, and its exit.
	CI func(ctx context.Context, repo, head, base, number, changed string) (out string, rc int)
}

// Refusal is a die of review-agent's: Msg is the line bash printed past "swarm: ".
type Refusal struct{ Msg string }

func (r Refusal) Error() string { return r.Msg }

// refuse is a Refusal of msg.
func refuse(msg string) error { return Refusal{Msg: msg} }
