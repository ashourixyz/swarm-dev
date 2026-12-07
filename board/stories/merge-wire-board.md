---
kind: code
status: blocked
epic: port-merge
risk: high
port: true
depends_on: [epic-guard-switch, epic-guard-reader, pr-hld-go, grants-port, next-ready-go, frame-board-fields, red-scan-switch, review-pass-go, readers-exit, port-merge-base, port-reconcile, port-release, port-wait-pr]
needs: epic-guard-switch: epic_unticketed and stage_gate's Go. epic-guard-reader: the reader for merge's reads. pr-hld-go: the HLD over a PR. grants-port: the HLD's grants. next-ready-go: BoardReady. frame-board-fields: the board's path in the repo. red-scan-switch: base_merged. review-pass-go: base_merged_from.; the epics this one waits on (readers-exit, port-merge-base, port-reconcile, port-release, port-wait-pr): this epic is planned ahead of them, so every story waits until they land
touches: [cmd/swarm/merge_board_reads.go, cmd/swarm/merge_board_reads_test.go]
estimate_lines: 240
easy: false
---

# Go that nothing runs: the board reads merge's guard, grant and lookup take from other packages

Needs epic-guard-switch (epic_unticketed and stage_gate's Go), epic-guard-reader (the Go reader that stands in for merge_read, merge_files, merge_gone and merge_from), pr-hld-go (the HLD over a PR), grants-port (the HLD's grants), next-ready-go (BoardReady), frame-board-fields (the board's path in the repo), red-scan-switch (base_merged) and review-pass-go (base_merged_from). Planned ahead of its dependency epics (the user, 2026-12-04 and 2026-12-06): it waits on them and the epics before them. risk high: these feed the epic guard and the grant. New cmd/swarm/merge_board_reads.go and its test: the funcs merge-guard-go, merge-protected-go, merge-route-go and merge-rounds-go take, each built over the other package's Go, one copy each. For the guard: epic_unticketed for one epic and stage_gate over all, with epic-guard-reader's reader over the PR's file list held in memory for the run, and the story's repo: value through internal/frontmatter. For the grant: the HLD over the PR with its moved answer, and that HLD's grants. For the lookup: the board's stories and epics, BoardReady and the board's path in the repo. For the rounds: base_merged and base_merged_from. The file is unregistered: no entry and no marker, so nothing runs it until merge-switch. Each func's signature holds only strings, []string, []byte, ints, bools and error, the shape this epic's internal/merge stories take, so it needs none of them; merge-switch assigns each one or wraps it in one closure.

**Done when:**
- Go tests over temp boards and a stub host, each want recorded from the bash with the commands in the PR: an unticketed epic and a ticketed one; a stage refusal; a deleted epic read at the base; a renamed epic's old path; a story naming another repo; an HLD granting merge, none, and a moved head; BoardReady on a ready and a blocked item; the board at the root and in a folder; base_merged and base_merged_from on a head an earlier run made and on one it did not.
- Each goes red on a worktree copy without .git with one rule broken (the file list read twice, a renamed epic read at its new path only, base_merged_from's answer dropped); the PR quotes the FAIL lines.
- gofmt -l . prints nothing; go vet ./... and go test ./... (internal/layers included) pass.
