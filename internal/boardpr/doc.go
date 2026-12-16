// Package boardpr holds the rules of swarm.sh board-pr, the lead's board edits, each in a worktree
// of its own on a branch board/<name>: the name rule, the kind of a board PR and the line open prints
// for it (kind.go), and start, which makes the worktree (start.go). Deps (deps.go) is what each step
// is handed: the repo, code host and store it reaches through, the bounds on their calls, and the
// frame's project and board.
//
// It also holds board-pr open's warning for a code story that no plan wrote (boardpr.go). A lead who
// writes a build's stories by hand, outside /plan-epic, skips its survey, skeptics, codex pass and
// critic, and nothing else notices. The warning never refuses the PR: filing a fix from an issue by
// hand is normal. Each of its functions takes what the caller read; none reads a file.
package boardpr
