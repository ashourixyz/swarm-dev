---
kind: code
status: blocked
epic: port-lead-queue-prs
port: true
depends_on: [next-story-reads-go, store-session-reads, handover-store-methods, foundation-exit, port-next]
needs: next-story-reads-go: boardstate.StoryPRs. store-session-reads: iface.Store.ReadFrom. handover-store-methods: iface.go:Store as it leaves it (shared touches part).; the epics this one waits on (foundation-exit, port-next): this epic is planned ahead of them, so every story waits until they land
touches: [internal/prqueue/events.go, internal/prqueue/events_test.go, internal/prqueue/testdata/events/, internal/iface/iface.go:Store Inode, internal/adapter/store/inode.go, internal/frontmatter/frontmatter_test.go:failing]
estimate_lines: 280
easy: false
---

# Go that nothing runs yet: the merges folded from events.tsv, and which stories merged

Needs next-story-reads-go (boardstate.StoryPRs), store-session-reads (iface.Store.ReadFrom, reused, never a second range read) and handover-store-methods (iface.go:Store as it leaves it, a shared touches part). events.go, rule for rule from bin/lib/lifecycle.sh:3029-3099: Events (lead_events' perl: the offset and inode in LEAD_EVENTS_AT, a shrunk or replaced log folded from its start, whole lines only, S, A and M lines in the log's order through internal/eventsoutcome's outcome cut, 0 on any merge line, 1 none or no log, 2 a failed write; the offset file through a temp file) and Merged (lead_merged's awk: an S or A line resets a story, M and G per PR, the one-PR slug rule, exact matches). The read is Stat for the size, Inode, ReadFrom at the saved offset, then Inode again: a change between the two inode reads folds nothing and keeps the file, so the next poll folds the new log from its start. The store gains Inode(path), as no method gives the inode perl's stat reads: iface.Store, a new internal/adapter/store/inode.go, and every Store double, internal/frontmatter's failing included. The agent name is report.AgentName (on main). Go testdata records the bash's outputs.

**Done when:**
- (1) Go tests: a partial last line left for next time, a shrunk log, a replaced log, a log replaced between the two inode reads, a merge line of each outcome, a story of two PRs with one merged, a build start after a merge resetting it, a slug with a slash skipped. (2) A fake-store test: a poll after an append calls ReadFrom at the saved offset and reads no byte before it; an unchanged log reads nothing new. (3) Each goes red on a worktree copy without .git with its rule broken; the PR quotes the FAIL lines. (4) gofmt -l . prints nothing; go vet ./... and go test ./... pass, the layer checks included; scripts/select-tests.sh --run passes.
