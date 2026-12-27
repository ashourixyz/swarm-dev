---
kind: code
status: ready
depends_on: []
touches: ["internal/boardpr/checks.go:checksFixMain", "internal/boardpr/checks_test.go:reserved prefix cases", "docs/reference-lead.md:board-pr open reserved slug line"]
estimate_lines: 80
easy: true
fix: true
loop: true
---

# board-pr open refuses a new story whose slug starts with conduct- or review-, as it refuses fix-main-

On 2026-12-27 the lead filed the story conduct-start-twice. Its builder took the story's slug as its agent name, `conduct-start-twice`, which is a conductor's name form (`conduct-<epic>`). `swarm.sh watch` then looked for an epic `start-twice` (`swarm: watch: no epic .../board/epics/start-twice.md`), and any command that reads an agent name as a conductor's could act on the builder as one. A review agent's name, `review-<slug>`, clashes the same way.

`internal/boardpr/checks.go:checksFixMain` (:183) already refuses a new `fix-main-*` story file. Refuse in the same place a new story file whose slug starts with `conduct-` or `review-`, with a line that names the slug, says why, and suggests a slug without the prefix. A story already on origin's base passes as today, so conduct-start-twice, in flight now, is not broken.

**Done when:**
- go test ./internal/boardpr/: a new story `conduct-x` and a new story `review-x` are each refused with the line. A new story `conductor-x` passes. A `conduct-x` story already on the base passes.
- On a worktree copy without .git, dropping the new check makes a case go red, and the PR quotes the FAIL line.
- gofmt -l . prints nothing. go vet ./..., errcheck, go test ./... and scripts/select-tests.sh --run pass.
