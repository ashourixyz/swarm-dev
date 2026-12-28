// Package initproject holds the rules of swarm.sh init, rule for rule from bin/lib/lifecycle.sh's
// init_project and its helpers. cmd/swarm's init entry runs it, after main's root check.
//
// project.go has the whole run, Project: every step below in init_project's order. repo.go has the git
// and CI steps: the root check, origin's default branch, CI, its gate, the hook and the commit step.
// board.go has the board's steps: Templates, the board's template files; Board's Copy, which copies
// the ones the board lacks and replaces an unedited older Board.base; and Board's Config and
// GitIgnore, the commented commit_trailers line and the .gitignore lines. claude.go has the steps in
// Claude Code only the user can take: ClaudeSteps, AutoModeSetUp and AutoModeDone. They read the
// user's Claude Code settings, which can hold tokens under env, and print no byte of them.
//
// The caller hands each its store, the templates folder, the project's paths and bash's printf %q.
// The package reads no environment and starts no process.
package initproject
