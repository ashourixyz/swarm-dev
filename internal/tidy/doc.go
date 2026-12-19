// Package tidy is `swarm.sh tidy`, ported from bin/lib/lifecycle.sh. board.go is `tidy --board`
// (tidy_board). tidy.go is `tidy [--yes]`: tidy_panes' loop over the panes it may close (Panes),
// tidy_worktrees (Worktrees) and kb_size (KBSize). cmd/swarm/tidy.go's runTidy wires both files to the
// adapters and the frame, but no entry runs it yet: tidy-switch registers it, and close-panes-wire
// builds its Closers.
package tidy
