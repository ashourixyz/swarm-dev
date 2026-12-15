---
status: active
hld: 2026-12-13-swarm-dev-v0-48-port-by-velocity-operator-merges
stage: v0.48.0
depends_on: []
---

# The newest lead on a board wins, and a superseded lead stops itself

## Goal

HLD goal 9. The newest lead on a board wins, by session id. A superseded lead stops itself and cannot take the lead back by looping. This epic is the part whose code is Go or Markdown today.

## Done when

**Done when:**
- Two sessions on one board, with two real session ids: the newer one that runs /swarm-dev:swarm takes the lead file. The older one's `next` prints `superseded: another lead took over at <time>, exit: end this session`. Running /swarm-dev:swarm again in the older session does not take the file back. The one typed command does. A /loop rerun in the same session changes nothing, and a side session that never runs /swarm-dev:swarm takes nothing.
- In the superseded session /swarm cancels its loop, starts no agent and no `wait --lead`, and ends the turn. The two-session proof shows no new agent and no further tick, and a test covers commands/swarm.md's text.
- In the superseded session `_lead-stop` allows the stop when next prints `superseded:`. In the current lead's session it still blocks. The kept step is never handed from one session to the other.
- The new session's `next` prints one line that names the old session's pid.
- A test with two made-up session ids pins the take-over, the `superseded:` line, the stop and the pid line, so none rests on the manual proof alone.
- The PR says how a `swarm.sh` call learns its session id, and that it reads no session log.

## Out of scope

- A superseded lead's refusal in `merge` and `board-pr`: both are bash (bin/swarm.sh:837, :840). They are stories in after-ports, after their ports.
- `wait --lead`'s `superseded:` exit: its lock is bash (bin/lib/lifecycle.sh:4535-4546), and port-lead-wait is outside the four patches. Contradiction 9.
- Listing or stopping a superseded lead's processes (after-ports).
- A lead lock that blocks.

## Constraints

- How a `swarm.sh` call learns its session id is open (HLD open question 3). Hooks get it (internal/hookinput/hookinput.go:29). It must not come from a session log (rules.md:33).
- lead-stop blocks the turn on next's step (internal/leadstop/verdict.go:38-41) and keeps that step per project, in .swarm/lead/stop-step (internal/leadstop/cache.go:20).
- hooks/lead-session.sh is rewritten by lead-project-go (port-agent-starts) and deleted by frame-label-wire (port-frame), after hook-stop-switch and hook-reminder-switch stop sourcing it (board/stories/frame-label-wire.md:7, :14). A story that puts session logic there needs a depends_on, or a home those ports carry over.
- hooks/ is a protected path. A new lead file is a lock take site, and a new SWARM_ name needs its row under docs/port/ (AGENTS.md:378). Signals stay in cmd/swarm/signals.go.
- Until the bash refusals land, an old lead that is mid-turn can still merge or open a board PR. Its next /swarm tick stops it.
- Each new line goes in the docs as its own list item (AGENTS.md:75).
- It carries `stage: v0.48.0`. If open question 3 has no answer when the other v0.48.0 epics are done, the lead asks the user whether to move it to v0.49.0.
- A story here may make a port story wait on it, but never waits on a port story, or on a story of an epic whose depends_on names a port epic (shared-pr-read, wake-floor). A plan or board PR that adds a depends_on here quotes a cycle walk (board/stories/order-board.md, Proofs). stages-and-releases' docs-pass story waits on this epic, the six group-1 gates wait on its from-tag story, and every port epic waits on a group-1 epic, so such a line closes a cycle that raises no error, and group 1 never readies.

**Areas:** internal/next, internal/leadstop, internal/hookinput, cmd/swarm, hooks, commands/swarm.md, docs, tests

**Your part:**

- You: decide where the three bash refusals go (contradiction 9). As planned, `merge`'s and `board-pr`'s wait for their ports, and `wait --lead`'s exit is not built.
- You, with the lead: run the two-session proof on one board. It needs a second Claude session that you open.
- You: type the take-back command if the wrong session ever takes the lead. /loop never runs it.

## Session id

Checked by the lead with the user on 2026-12-15 (session-id-proof), on Claude Code v2.1.347. Session A was the lead (`c95dda88-6e8a-4d07-bb1f-02807083f757`, `CLAUDE_PID` 27797). Session B was started as `claude --plugin-dir /tmp/sid-proof`, a scratch plugin whose one Stop hook appended the hook input's `session_id` to a file. The shell's values came from `! echo $CLAUDE_CODE_SESSION_ID $CLAUDE_PID` typed in each session, and from the Bash tool.

| Check | Shell | Hook | Holds |
|---|---|---|---|
| A and B differ | A `c95dda88…`, B `161d1996…` | | yes |
| B after `/clear` | `d6bae1d4…` | `d6bae1d4…` | yes (new id, same both sides) |
| B after `/compact` | `d6bae1d4…` pid 42579 | `d6bae1d4…` | yes (id kept) |
| B before `/clear` (after resume) | `43370c67…` pid 27273 | `43370c67…` | yes |
| B after the second `/clear` | `6b1da397…` pid 27273 | `6b1da397…` | yes (new id; `CLAUDE_PID` kept) |
| B after `claude --resume 43370c67…` | `43370c67…` pid 27273 | `43370c67…` | yes (id kept; `CLAUDE_PID` changed, 42579 → 27273) |
| `!` command carries the id | yes | | yes |
| `CLAUDE_PID` is the session's own process | `ps -p 27273`: `claude --plugin-dir /tmp/sid-proof --resume 4337…` | | yes |
| No agent in `.swarm/agents.tsv` has A's or B's id | none | | yes |
| A `/loop` job does not outlive `/clear` | `/loop 1m` set under `d6bae1d4…` ticked at 08:49 and 08:50 under `43370c67…` | same | **no** |

Auto-compact was not checked: it cannot be started on demand, so `/compact` stood in for it. A dynamic `/loop` was not checked separately; the cron form was. The loop stopped when B was quit.

**Failed:** a `/loop` job outlives `/clear` and ticks under the new id. So a lead whose loop survives `/clear` claims as a new session, and the old claim's stop guard no longer fits it. By session-id-proof's Done when, the story stays open, and lead-claim-cmd, next-superseded-line, next-took-over-line and lead-stop-superseded are re-scoped before any of them builds. Neither id alone is stable across both events: `CLAUDE_CODE_SESSION_ID` changes on `/clear` and is kept on `--resume`; `CLAUDE_PID` is kept on `/clear` and changes on `--resume`.

Rerun on the pair (2026-12-15): the /loop job's ticks after /clear ran in the same process, whose CLAUDE_PID was kept across /clear, so under the pair rule the loop stays the same lead. The check holds. The four stories that read the id now take identity as the pair (session id, CLAUDE_PID with its start), either half matching, on the user's go.
