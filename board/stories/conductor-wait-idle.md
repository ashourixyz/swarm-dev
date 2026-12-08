---
kind: code
status: blocked
epic: v041-fixes-speed
fix: true
depends_on: [bg-running-binary, ]
needs: bg-running-binary: internal/bgtasks and the _bg-running entry (bg_running in Go), which this adds a --between form to.; the epics this one waits on (): this epic is planned ahead of them, so every story waits until they land
touches: [internal/bgtasks/between.go, internal/bgtasks/between_test.go, cmd/swarm/bg_running.go:--between form, bin/lib/agents.sh:tell deliver, bin/lib/agents.sh:bg_running callers' turn check, bin/lib/lifecycle.sh:bg_running callers' turn check, internal/stalls/stalls_test.go:idle conductor exit case, tests/tell_note_test.sh:between turns case, docs/reference-lead.md:tell, tests/status_states_test.sh:between turns case]
estimate_lines: 200
easy: false
---

# An agent whose only background task is a swarm.sh wait or watch counts as between turns, so tell reaches it

Needs bg-running-binary (helpers-panes): internal/bgtasks and the `_bg-running` entry, bg_running in Go, which this extends. Rescoped in place: the Go lives in internal/bgtasks, not internal/panes/bgrunning.go as the old touches said. https://github.com/ashourixyz/swarm-dev/issues/1502, asks 1 and 3: a conductor that ends its turn with its own `swarm.sh watch` still running stays `working` for hours (2h22m, 3h44m, 4h05m on 2026-12-07): status lists it working, next says it is still working, `tell <conductor> note` prints noted but never prompts it, and close refuses it. The cause is bg_running's swarm_wait rule: a background swarm.sh wait counts as running at any age. New file internal/bgtasks/between.go: Between(tasks, herdr state) is true when herdr reports `done` or `idle` and every live task is a swarm.sh wait or watch; a live task that is not one keeps the agent busy, as today. `_bg-running --between` prints it. tell's delivery (bin/lib/agents.sh), status, close and next's conductor line (the bg_running callers at bin/lib/agents.sh:1585, 1684 and 1707, bin/lib/lifecycle.sh:3839 and 4145) ask `--between` where they ask whether the agent's turn ended, so a note prompts it and the wait keeps running. stalls' `idle: conductor <name> is idle with <slug> startable` keeps its `tell <name> note` exit, which now reaches it: a test says so. The PR body says Refs #1502, or Closes #1502 when watch-merged-line has merged first. It names tell-switch as the story that moves tell's caller to Go. cmd/swarm gains files from many stories of this epic at once: name every helper after its file, so two siblings never redeclare a name in the merge queue.

**Done when:**
- (1) go test ./internal/bgtasks/ passes with a session log whose turn ended with only a background `swarm.sh watch` live (between turns) and one with a background `make test` live (busy). (2) tests/tell_note_test.sh: `tell <agent> note` with herdr reporting `done` and only a swarm.sh watch live prompts the agent (the herdr stub logs the prompt) and prints noted and prompted. (3) tests/status_states_test.sh shows a conductor whose only live task is a swarm.sh watch as between turns, not working, while one with a live make test stays working. (4) internal/stalls' test has the idle-conductor case with its `tell <name> note` exit. (5) docs/reference-lead.md's tell entry says a note reaches an agent whose only live task is a swarm.sh wait or watch. Each case fails when its part is removed, proved on a worktree copy without .git (AGENTS.md).
