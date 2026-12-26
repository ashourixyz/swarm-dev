// Package tidy is `swarm.sh tidy`, ported from bin/lib/lifecycle.sh. board.go is `tidy --board`
// (tidy_board). tidy.go is `tidy [--yes]`: tidy_panes' loop over the panes it may close (Panes),
// tidy_worktrees (Worktrees) and kb_size (KBSize). cmd/swarm/tidy.go's runTidy wires both files to the
// adapters and the frame, and cmd/swarm/tidy_entry.go registers it as the tidy entry, with the Closers
// cmd/swarm/close_panes.go builds. ends.go is .swarm/pr-ends.tsv, the ended PRs reconcile records.
package tidy
