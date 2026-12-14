---
kind: code
status: ready
fix: true
touches: [internal/finishsafe/finishsafe.go:Move, internal/finishsafe/finishsafe_test.go, tests/finish_test.sh:moved]
estimate_lines: 160
---

# Write status: done into a story file that moves to done/

Fixes https://github.com/ashourixyz/swarm-dev/issues/2035. Brought into v0.48.0 by the user on 2026-12-14. port-reconcile picks the bash side up as it stands.

On a board outside a git repo, reconcile's merged loop sends a merged story to `delete_item` (bin/lib/board.sh:2334-2336, :1338-1342). That runs `_finish-safe`, which renames the file as it is (internal/finishsafe/finishsafe.go:105), then drops its state. Live status lives only in the state file (internal/frontmatter/writer.go:44-51), so the moved file keeps its old `status: review` or `blocked`, and the `done` is lost.

Change `finishsafe.Move` so the file it moves into `done/` says `status: done` in its front matter, replacing the line it had or adding one. The rest of the file stays byte for byte. New logic goes in Go, as AGENTS.md's port rule says.

`unblock` writes the state file, not the story (internal/unblock/unblock.go:216), by design. So the issue's third point is no bug: the story's comment on the issue says so, and this story changes nothing there.

The issue's first point, a merged story left in `stories/` with `status: review`, has no confirmed trigger. The builder reproduces it once on a board outside a repo, with a story whose PR merged on GitHub, through `swarm.sh reconcile`. If it reproduces, the PR names the cause and the story filed for it. If not, the PR says so.

**Done when:**
- A finishsafe_test.go case (a new file): a story with `status: review` moved by `Move` lands in `done/` with `status: done`, and every other line the same. Falsified by removing the write: the case goes red.
- A case: a file with no `status:` line gets one.
- A tests/finish_test.sh case on a board outside a repo: after `swarm.sh reconcile` of a merged story, `grep '^status:' stories/done/<slug>.md` prints `status: done`.
- The PR quotes the reproduction run for the first point and its result.
