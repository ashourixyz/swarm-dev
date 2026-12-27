// Package tidy is `swarm.sh tidy`, ported from bin/lib/lifecycle.sh. board.go is `tidy --board`
// (tidy_board). tidy.go is `tidy [--yes]`: tidy_panes' loop over the panes it may close (Panes),
// tidy_worktrees (Worktrees) and kb_size (KBSize). oldlead.go, which bash never had, is plain tidy's last
// section, a superseded lead's processes (OldLeads), and oldstop.go is `tidy --stop-old-lead`, which sends
// them TERM (StopOldLeads). cmd/swarm/tidy.go's runTidy, with tidy_stop.go for that form, wires the files to the
// adapters and the frame, and cmd/swarm/tidy_entry.go registers it as the tidy entry, with the Closers
// cmd/swarm/close_panes.go builds. origin.go is `tidy --delete-origin` (DeleteOrigin), whose form is
// cmd/swarm/tidy_origin.go, and the rule on a branch's PRs board-pr done shares (OriginStates). ends.go is .swarm/pr-ends.tsv, the ended PRs reconcile records.
package tidy
