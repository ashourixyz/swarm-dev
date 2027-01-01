// Package boardpr holds the rules of swarm.sh board-pr, the lead's board edits, each in a worktree
// of its own on a branch board/<name>: the name rule, the kind of a board PR and the line open prints
// for it (kind.go), and its three steps: start, which makes the worktree (start.go); open (open.go),
// which runs its checks (checks.go), then commits, pushes and opens the PR (publish.go); and done, which
// removes the branch and the worktree (done.go). Deps (deps.go) is what each step is handed: the repo,
// code host and store it reaches through, the bounds on their calls, the frame's project and board, and
// what open alone reads. cmd/swarm/board_pr.go runs them, as bash's board_pr did.
//
// It also holds open's warning for a code story that no plan wrote (boardpr.go, which open.go reads the
// files for). A lead who writes a build's stories by hand, outside /plan-epic, skips its survey,
// skeptics, codex pass and critic, and nothing else notices. The warning never refuses the PR: filing a
// fix from an issue by hand is normal.
//
// Open warns too of each Markdown link to a file its PR deletes (links.go).
package boardpr
