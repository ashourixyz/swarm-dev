---
kind: code
status: blocked
epic: v041-fixes-speed
fix: true
depends_on: [codex-web-go, ]
needs: codex-web-go: internal/codexstart's Provider and WebSearch, which doctor reports from.; the epics this one waits on (): this epic is planned ahead of them, so every story waits until they land
touches: [internal/doctor/doctor.go:codex check, internal/doctor/doctor_test.go:codex provider cases, cmd/swarm/doctor.go:codex config read, cmd/swarm/doctor_test.go:codex provider cases, docs/running.md:doctor codex line]
estimate_lines: 130
easy: false
---

# swarm.sh doctor reports codex's provider and whether codex_web can search on it

Needs codex-web-go: internal/codexstart's Provider and WebSearch. Retires the facts of the memory note codex-review-no-web-search; the PR says so. doctor's codex check (internal/doctor/doctor.go:319-325) says only whether the CLI is there. Facts gains CodexProvider and CodexWeb; cmd/swarm/doctor.go reads config.toml through the store and fills them with internal/codexstart. doctor prints `codex: provider <p>, codex_web <setting>: <live|off>` and, on Bedrock with codex_web = live, that search is off there. The line says it describes the pane codex: `codex exec review` never searches. The provider read is the one codex-web-go put in internal/codexstart; doctor writes no second copy.

**Done when:**
- (1) go test ./internal/doctor/ and ./cmd/swarm/ pass with cases: no codex config, provider openai with live, bedrock with live (search off), codex_web off. (2) docs/running.md's doctor list has the line, its own item. Each case fails when its part is removed, proved on a worktree copy without .git (AGENTS.md).
