---
kind: code
status: blocked
epic: v041-fixes-speed
fix: true
depends_on: []
needs: the epics this one waits on (): this epic is planned ahead of them, so every story waits until they land
touches: [bin/settings/325-tidy_minutes, internal/config/config_test.go:tidy_minutes case, docs/reference-models.md:tidy_minutes setting, README.md:tidy_minutes lever, AGENTS.md:tidy_minutes lever]
estimate_lines: 60
easy: false
---

# A tidy_minutes setting, default 60, that the drive's tidy timer and optimise read

The epic's tidy item. New setting file bin/settings/325-tidy_minutes in settings.go's form: default 60, the check a whole number of at least 1, and its row. Nothing reads it yet: drive-entry-go's tidy timer and optimise-tidy do. Docs, each its own item or line: docs/reference-models.md's settings list, README.md's and AGENTS.md's Levers lines (Control: what it changes and what it costs), and docs/method.md's configuring section if it lists settings by hand.

**Done when:**
- (1) swarm.sh config prints tidy_minutes = 60 on a project with no line, and refuses 0 and a word, naming the file and line. (2) go test ./internal/config/ passes with the setting's default and check. (3) tests/doc_check_test.sh passes. Each case fails when its part is removed, proved on a worktree copy without .git (AGENTS.md).
