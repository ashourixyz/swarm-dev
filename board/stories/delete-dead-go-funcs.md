---
kind: chore
status: ready
port: true
depends_on: []
touches: [cmd/swarm/merge_board_reads.go, cmd/swarm/status.go, internal/adapter/herdr/held.go, internal/agentstate/idle.go, internal/bgtasks/bgtasks.go, internal/boardsnap/snapshot.go, internal/brief/review_head.go, internal/closeagent/close.go, internal/collected/collected.go, internal/config/keys.go, internal/drive/plan.go, internal/ghcache/files.go, internal/hld/hld.go, internal/merge/gh.go, internal/noagent/events.go, internal/optimise/ci.go, internal/prqueue/prs.go, internal/review/heads.go, internal/sections/sections.go, internal/story/role.go, internal/waitpr/checks.go, internal/watch/merged.go, tests/report_snapshot_test.sh]
estimate_lines: 700
---

# Delete the Go functions no shipped program can reach

The user asked for this on 2026-12-30. `golang.org/x/tools/cmd/deadcode ./...` names 45 functions that are unreachable on both darwin and linux. With `-test` it names 1, so tests alone keep the others.

- `cmd/swarm/merge_board_reads.go`:  unreachable func
- `cmd/swarm/merge_board_reads.go`:  unreachable func
- `cmd/swarm/merge_board_reads.go`:  unreachable func
- `cmd/swarm/status.go`:  unreachable func
- `internal/adapter/herdr/held.go`:  unreachable func
- `internal/agentstate/idle.go`:  unreachable func
- `internal/bgtasks/bgtasks.go`:  unreachable func
- `internal/boardsnap/snapshot.go`:  unreachable func
- `internal/boardsnap/snapshot.go`:  unreachable func
- `internal/boardsnap/snapshot.go`:  unreachable func
- `internal/boardsnap/snapshot.go`:  unreachable func
- `internal/boardsnap/snapshot.go`:  unreachable func
- `internal/boardsnap/snapshot.go`:  unreachable func
- `internal/boardsnap/snapshot.go`:  unreachable func
- `internal/boardsnap/snapshot.go`:  unreachable func
- `internal/boardsnap/snapshot.go`:  unreachable func
- `internal/boardsnap/snapshot.go`:  unreachable func
- `internal/boardsnap/snapshot.go`:  unreachable func
- `internal/boardsnap/snapshot.go`:  unreachable func
- `internal/boardsnap/snapshot.go`:  unreachable func
- `internal/boardsnap/snapshot.go`:  unreachable func
- `internal/boardsnap/snapshot.go`:  unreachable func
- `internal/boardsnap/snapshot.go`:  unreachable func
- `internal/boardsnap/snapshot.go`:  unreachable func
- `internal/brief/review_head.go`:  unreachable func
- `internal/closeagent/close.go`:  unreachable func
- `internal/collected/collected.go`:  unreachable func
- `internal/config/keys.go`:  unreachable func
- `internal/drive/plan.go`:  unreachable func
- `internal/ghcache/files.go`:  unreachable func
- `internal/hld/hld.go`:  unreachable func
- `internal/merge/gh.go`:  unreachable func
- `internal/merge/gh.go`:  unreachable func
- `internal/merge/gh.go`:  unreachable func
- `internal/noagent/events.go`:  unreachable func
- `internal/noagent/events.go`:  unreachable func
- `internal/noagent/events.go`:  unreachable func
- `internal/optimise/ci.go`:  unreachable func
- `internal/prqueue/prs.go`:  unreachable func
- `internal/review/heads.go`:  unreachable func
- `internal/sections/sections.go`:  unreachable func
- `internal/sections/sections.go`:  unreachable func
- `internal/story/role.go`:  unreachable func
- `internal/waitpr/checks.go`:  unreachable func
- `internal/watch/merged.go`:  unreachable func

**Scope:**
- Delete each one, with the types, constants and variables only it used. Run the tool again after each round until nothing new shows.
- A test that checks only deleted code goes with it. A test that uses a deleted function to check code that stays is changed to do so without it, and still fails when that code breaks.
- Keep a function that turns out to be needed, such as one behind a build tag or one a script runs, and say why in the PR.
- Change no behaviour. Leave the commands `register(` names: delete-dead-go-entries has those.
- This story's `touches` lists each `tests/` path the PR changes, by its exact path, before the PR is ready.

**Done when:**
- The tool, run as above for darwin and linux, names nothing but what the PR keeps with a reason.
- The PR lists each test it deleted, with the deleted function it checked.
- CI is green.
