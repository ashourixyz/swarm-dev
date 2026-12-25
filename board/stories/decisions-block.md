---
kind: code
status: ready
fix: false
depends_on: []
touches: [internal/frontmatter, internal/next/lead.go:kind lead owner's-decision line, internal/status, board-pr open's check, docs/reference-lead.md:pre-answered decisions]
estimate_lines: 250
easy: false
---

# A decision the user answers ahead of time lives on the board, and `next` acts on it

Issue https://github.com/ashourixyz/swarm-dev/issues/2144. When the user will be away, they answer a lead story's **You:** steps or grant a release step in chat. swarm-dev has no field for that answer. It ends up in the lead's session memory, which another lead or a new machine never sees, or in board prose like board/hld/2026-12-13-swarm-dev-v0-48-port-by-velocity-operator-merges.md § User decisions, which `next`, the gate and `status` don't parse. They keep printing the story as `an owner's decision` after the user has answered. This came up again on 2026-12-15 (order-board and the v0.48.0 release steps) and on 2026-12-18 (v0.48.2's stable move, recorded only in session memory until the board PR that filed this story).

Add a `decisions:` block to a story, epic or HLD. Each line holds the **You:** step's id, the answer, the date and who gave it. `next`, the gate and `status` treat a `kind: lead` story whose **You:** steps all have a decision as the lead's to run, with no user stop, and name the decision when they act on it. `board-pr open` refuses a decision that names no existing **You:** step. Grants (`epics`, `stories`, `merge`, `release`) stay as they are: a decision covers one named step, never a whole class of steps.

This is new behaviour, so it goes in a minor, and it lands in Go (AGENTS.md:372-374). The user schedules it: v0.49.0 or after stage 3.

**Done when:**
- Go tests cover a kind: lead story with every **You:** step decided (no owner's-decision line from next, and a line naming the decision), one with a step undecided (the line stays), and a decision naming no step (board-pr open refuses it). Each goes red with its rule broken in a worktree copy without .git, and the PR quotes the FAIL lines.
- docs/reference-lead.md gives the block's form.
- gofmt -l . prints nothing; go vet ./..., go test ./..., the layer checks and scripts/select-tests.sh --run pass.
