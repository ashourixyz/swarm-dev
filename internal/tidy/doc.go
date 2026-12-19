// Package tidy is `swarm.sh tidy`, ported from bin/lib/lifecycle.sh. board.go is `tidy --board`
// (tidy_board). tidy.go is `tidy [--yes]`: tidy_panes' loop over the panes it may close (Panes),
// tidy_worktrees (Worktrees) and kb_size (KBSize). Nothing runs tidy.go yet: close-tidy-wire wires it
// to the adapters and the frame, and close-panes-wire builds its Closers.
package tidy
