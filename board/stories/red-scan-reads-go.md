---
kind: code
status: blocked
epic: port-wait-pr
port: true
depends_on: [frame-report-fields, readers-exit]
needs: frame-report-fields: the agent name rule in the frame, which build_started's agent line match uses.; the epics this one waits on (readers-exit): this epic is planned ahead of them, so every story waits until they land
touches: [internal/eventreads/eventreads.go, internal/eventreads/eventreads_test.go, scripts/test-map.tsv:internal/eventreads row]
estimate_lines: 180
easy: false
---

# Go that nothing runs: a build's start and a base-merged head, read from events.tsv

Needs the agent name rule as frame-report-fields hands it to the frame. Planned ahead of its dependency epics (2026-12-06): every story waits on readers-exit and the epics before it. New rules package internal/eventreads, through iface.Store and internal/eventsoutcome (on main), rule for rule. build_started (bin/lib/lifecycle.sh): the time of <slug>'s newest ok story or escalate line, or ok agent line for its agent name; empty with none. base_merged (bin/lib/merge.sh): <sha> is a `merge <slug> base-merged <sha>` line, with or without ` from <head>`, or any story's when <slug> is empty. Each outcome is read without its key=value tail. If port-next's Go already reads base_merged_from's or base_accepted_from's lines, this reuses that reader and the PR says so (P3). The red scan and watch take these as functions; red-scan-switch gives bash's two functions the binary.

**Done when:**
- Go tests over fixture events.tsv files, each want recorded from the bash with the commands in the PR: a story line, an escalate line, an agent line under the agent name, a failed line skipped, none; base-merged with and without `from`, another slug's, an empty slug, a key=value tail.
- Each goes red on a worktree copy without .git with one rule broken (the tail kept, the newest line not taken, the empty slug ignored); the PR quotes the FAIL lines.
- gofmt -l . prints nothing; go vet ./..., go test ./... (internal/layers included) and scripts/select-tests.sh --run pass.
