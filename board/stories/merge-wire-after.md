---
kind: code
status: blocked
epic: port-merge
risk: high
port: true
depends_on: [reconcile-switch, reconcile-arms, story-note-switch, ready-tell-go, clear-red-go, fix-main-switch, fix-notes-switch, fix-reads-switch, release-upgrade-switch, conduct-names-go, close-idle-switch, tell-switch, readers-exit, port-merge-base, port-reconcile, port-release, port-wait-pr]
needs: reconcile-switch: reconcile's Go and its die file. reconcile-arms: `_close-idle-start` through bridge.go. story-note-switch: StoryNote. ready-tell-go: ReadyTell. clear-red-go: ClearRed. fix-main-switch: newFixMain and `_fix-main-story`'s Go. fix-notes-switch: MainNotes. fix-reads-switch: MainKey and CIData. release-upgrade-switch: release_parent and the upgrade. conduct-names-go: the conductor's name. close-idle-switch: the close waiter. tell-switch: tell's Go.; the epics this one waits on (readers-exit, port-merge-base, port-reconcile, port-release, port-wait-pr): this epic is planned ahead of them, so every story waits until they land
touches: [cmd/swarm/merge_after_steps.go, cmd/swarm/merge_after_steps_test.go]
estimate_lines: 280
easy: false
---

# Go that nothing runs: the steps merge starts once a PR has merged, built from other packages

Needs reconcile-switch (reconcile's Go and its die file), reconcile-arms (`_close-idle-start` through bridge.go), story-note-switch (StoryNote), ready-tell-go (ReadyTell), clear-red-go (ClearRed), fix-main-switch (newFixMain and `_fix-main-story`'s Go), fix-notes-switch (MainNotes), fix-reads-switch (MainKey and CIData), release-upgrade-switch (release_parent and the upgrade), conduct-names-go (the conductor's name), close-idle-switch (the close waiter) and tell-switch (tell's Go, for the pull-forward nudge). Planned ahead of its dependency epics (the user, 2026-12-04 and 2026-12-06): it waits on them and the epics before them. risk high: these are what a merge starts. New cmd/swarm/merge_after_steps.go and its test: the funcs merge-after-go, merge-after-routes-go and merge-direct-go take, each built over the other package's Go in-process where merge-calls-swap left a binary call, one copy each. Reconcile with its die line read from its own die file; the story note; the ready tell; the red-main clear; fix-main for a red main; the main notes, the main key and the CI data; a Finish PR's close when idle, through reconcile-arms' `_close-idle-start` in bridge.go, as close_when_idle's starter stays bash (port-close's plan); release_parent and the upgrade; the conductor's name for a Finish PR; and the tell nudge. The file is unregistered: no entry and no marker, so nothing runs it until merge-switch. Each func's signature holds only strings, []string, []byte, ints, bools and error, the shape this epic's internal/merge stories take, so it needs none of them; merge-switch assigns each one or wraps it in one closure.

**Done when:**
- Go tests through stub adapters and a temp project, each want recorded from the bash with the commands in the PR: reconcile passing and dying with its line; a story note; a ready tell; a clear that fails; fix-main on a red with a note: line; a Finish PR's close started through the bridge; release_parent and an upgrade; a nudge sent and one that fails.
- Each goes red on a worktree copy without .git with one rule broken (the die file not read, the bridge call skipped, the nudge sent with no tell: answer); the PR quotes the FAIL lines.
- gofmt -l . prints nothing; go vet ./... and go test ./... (internal/layers included) pass.
