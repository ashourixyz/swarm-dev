---
kind: docs
status: ready
port: true
depends_on: []
touches: [AGENTS.md:While the port to Go runs]
estimate_lines: 15
easy: true
---

# AGENTS.md stops describing the Go port as still running

**Scope:**

The port ended in December 2026, and v0.52.0 removed the last bash tests. AGENTS.md still has a rule that starts "While the port to Go runs", and it links to the v0.48 HLD. That link stops https://github.com/ashourixyz/swarm-dev/pull/3314, which takes the finished HLD off the board: `TestDocsTextNamesWhatExists` fails on a link to a file that is gone.

- Keep the part that still holds: new commands and new logic land in Go, a command as its own file under `cmd/swarm/` with its rules in a package under `internal/`, and logic in the package that already has its area.
- Drop what only the port needed: the fix that rides in the porting PR, that PR's test, the link to the HLD, and the exception that names a port story.
- Bash is left on purpose in the starter and the hooks. Say that a fix there lands in place, with a Go test. Check which files those are before you name them, and keep the exception for an agent's brief only if a brief is still bash.
- Change no other rule. If another line in AGENTS.md, docs/ or commands/ still speaks of the port as running, list it in the PR and leave it.

**Done when:**
- `grep -n 'port-by-velocity' AGENTS.md docs commands -r` finds nothing.
- `go test -run TestDocsText ./cmd/swarm` passes here, and also with `board/hld/2026-12-13-swarm-dev-v0-48-port-by-velocity-operator-merges.md` moved away. The PR says both were run. The file is back in place before the commit.
- The diff changes only AGENTS.md, apart from the story's own file.
