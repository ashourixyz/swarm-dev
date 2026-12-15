---
kind: code
status: blocked
epic: port-conduct
risk: high
port: true
depends_on: [conduct-names-go, conduct-env-go, merge-rule-go, start-agent-go, free-name-go, workspaces-go, require-checks-go, name-clash-all-starts, close-tabs-go, state-writer-switch, note-path-go, readers-exit, port-story, port-merge]
needs: conduct-names-go: conductor.Name. conduct-env-go: EpicEnv and internal/conduct. merge-rule-go: allowrule.Stop. start-agent-go: Start. free-name-go: FreeName. workspaces-go: EpicWorkspace and WORKSPACE_SEP. require-checks-go: RequireClaude. name-clash-all-starts: start_conductor's clash check. close-tabs-go: the tab close. state-writer-switch: the board-state writer and its lock. note-path-go: internal/notes' inbox path.; the epics this one waits on (readers-exit, port-story): this epic is planned ahead of them, so every story waits until they land
touches: [internal/conduct/start.go, internal/conduct/start_test.go, internal/conduct/testdata/start/]
estimate_lines: 290
easy: false
---

# Go that nothing runs yet: start_conductor's rules, refusals and order

Needs conduct-names-go (conductor.Name), conduct-env-go (EpicEnv, in the same package), merge-rule-go (allowrule.Stop), start-agent-go (internal/start Start), free-name-go (FreeName), workspaces-go (EpicWorkspace and WORKSPACE_SEP), require-checks-go (RequireClaude), name-clash-all-starts (start_conductor's early full-name clash check, carried over as it stands), close-tabs-go (the tab close), state-writer-switch (the board-state writer with its lock) and note-path-go (internal/notes' inbox path; exported here if it is not, then internal/notes/notes.go:inbox path joins touches). internal/conduct/start.go: Start, rule for rule from start_conductor (bin/lib/build.sh:2593-2660): --backlog and an epic file named backlog; the epic slug; the backlog-name clash; the epic file; parent: as the label, checked, and not the lead agents' label; allowrule.Stop, then RequireClaude, then EpicEnv, then the clash check, then FreeName; the brief written to .swarm/briefs/conduct-<epic>.md; an old report's `report` event line with its UTC mtime (internal/events), then its removal; EpicWorkspace, its placeholder tab closed on every return; Start with PANE_WORKSPACE, tab <epic> (the conductor's name for the backlog), role conduct and pane name conductor; the five inbox files removed only after the start; the `workspace` line; a later epic set active in BOARD_STATE_DIR, a failed write reported and never fatal. The brief text and EpicEnv's front-matter read come in through Deps, filled by the entry (conduct-go), since both are read in wiring. A refused start changes nothing on disk, as today. Its file adds no package comment (conduct-env-go's env.go holds it). Nothing calls it until conduct-go. risk high: every conductor start, with the merge-rule stop first.

**Done when:**
- (1) Go tests over fakes from the bash's recorded outputs, one per refusal (bad slug, backlog clash, no epic file, bad parent, the lead agents' label, the merge-rule stop, no claude, an env refusal, a name clash, a held name), each with no file written and no tab left; a start that fails with the placeholder closed; a later epic set active; an unwritable board state reported with exit 0; an old report's event line. (2) An order test: with every check failing at once, the merge-rule stop is the one reported; then with that passing, RequireClaude; and so on down the order. (3) On a worktree copy without .git, a test goes red with the inbox removed before the start, with the placeholder left open on a failed start and with the merge-rule stop after FreeName; the PR quotes the FAIL lines. (4) gofmt, go vet, go test ./... and the layer checks pass.
