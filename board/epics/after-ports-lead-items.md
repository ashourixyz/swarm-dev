---
status: active
parent: after-ports
hld: 2026-12-13-swarm-dev-v0-48-port-by-velocity-operator-merges
stage: v0.49.0
depends_on: [port-close, port-story, port-review-agent, port-board-writers, port-board-pr, port-reconcile, port-merge, port-merge-base, port-wait-pr, newest-lead, gh-budget, shared-pr-read]
---

# Three lead items: `log-finding --stale`, a conductor's note to the lead, and a superseded lead's refusal

## Goal

The three small v0.49.0 items of after-ports that each wait on a port: a stale finding gets its own outcome, a conductor can reach the lead in one poll, and a superseded lead cannot merge or open a board PR.

## Done when

**Done when:**
- `swarm.sh log-finding --stale "<why>"` logs a finding the code had already fixed, with an outcome of its own in the reports.
- A conductor can send the lead a note, and `wait --lead` prints a line for it within one poll. The conductor's brief sends a refused merge that way when it happens. Issues 2032 and 2033 are told.
- A superseded lead's `merge` and `board-pr` refuse, and say another lead took over at <time>. The current lead's run as before.

## Out of scope

- `merge --asked` (merge-asked) and the wake floor (wake-floor).
- `wait --lead`'s `superseded:` exit: port-lead-wait is outside the four patches (contradiction 9).
- The rest of after-ports: tidy (after-ports-tidy) and `gh_api` (after-ports-gh-api).
- The other 9 stage-3 epics: v0.49.0 does not wait on them (HLD:513).

## Constraints

- A new flag or command is a feature, and a merged feature blocks every patch until the next minor (docs/reference-merging.md:1721). Nothing here merges until the last port patch is cut (HLD:483).
- These are Go now: `log-finding` is internal/logfinding with cmd/swarm/logfinding.go (port-board-writers), and a stale outcome goes in internal/outcomes. `tell` sends a note only to a conductor (cmd/swarm/tell.go), and the note path is internal/conductornote (port-reconcile). The conductor's stop rules came over in conduct-stop-rules-go (port-story).
- `merge` and `board-pr` are Go (port-merge, port-board-pr): internal/merge and cmd/swarm/board_pr.go.
- The superseded lead's record is newest-lead's lead file.
- Listed on the plan's board PR under the carve-out (HLD:474): merge's superseded refusal.
- stage3-exit lists stage 3's markers and names, so a new name is added there.
- It carries `stage: v0.49.0`.

**Areas:** internal/logfinding, cmd/swarm/logfinding.go, internal/outcomes:stale, internal/conductornote, cmd/swarm/tell.go, internal/leadfile, internal/merge:lead check, cmd/swarm/board_pr.go, commands/swarm.md:conductor brief, README.md:wait --lead lines, AGENTS.md:Commands log-finding line, docs/reference-logs.md:log-finding, docs/reference-lead.md:wait --lead lines, docs/reference-merging.md:merge refusals, tests

**Planned (2026-12-23):** six stories: log-finding-stale, flow-stale-count, conductor-merge-note, superseded-board-pr, superseded-merge and lead-items-issues.
Their depends_on:
- log-finding-stale: stage3-exit.
- flow-stale-count: stage3-exit and log-finding-stale, since one of its cases writes its row with the real `swarm.sh log-finding --stale`.
- conductor-merge-note: stage3-exit.
- superseded-board-pr: stage3-exit.
- superseded-merge: stage3-exit.
- lead-items-issues: stage3-exit and conductor-merge-note, whose merged PR both issue comments name.

superseded-board-pr and superseded-merge both give nextLeadSuperseded the command's name, and both name `cmd/swarm/next_lead.go:nextLeadSuperseded` in touches. So neither waits on the other, and the conductor's clash rule builds them one after the other.
superseded-merge is the one `risk: high` story and the one carve-out story (HLD:474): it changes internal/merge, so this board PR lists it and writes it `later`. The lead sets it ready on your go of 2026-12-13.
Every story waits on stage3-exit, so none is ready before the last port patch is cut (HLD:484).
stage3-exit's step 1 starts only once every other stage-3 epic has left the board (board/stories/stage3-exit.md:32), so this epic waits on those 9 epics too, though HLD:515 and Out of scope say v0.49.0 does not. That is the accepted reading of "the last port patch", as in after-ports-tidy's Planned paragraph.
This board PR also edits board/stories/event-rules-go.md, so its port of the events rule carries `log-finding:stale`.

**Decided by the lead (2026-12-23), as the plan proposed; the user may overrule either:**
- No new `tell` form. The to-lead note is the path: the conductor's brief already names its exact file, and wait --lead prints its `note:` line on the next poll (internal/brief/conduct.go:123-125, internal/leadagents/tolead.go). conductor-merge-note sends a refused merge that way.
- A stale finding shows in flow's reviewers section, in a `stale` column of its own (flow-stale-count). outcomes, retro, the recurring block and the other readers show no stale row.

**Folded into v0.49.0 (2026-12-26):** on the user's choice, this epic's stories no longer wait on stage3-exit. They build now beside stage 3's last ports and ship in the one v0.49.0 release, which is cut once they and stage 3 have merged. port-guard is done, so the guard is Go on main. A story's text that says it waits on stage3-exit is out of date.

**Your part:**

- You: your go of 2026-12-13 covers the carve-out stories here. The plan's board PR lists them.
- Lead: set these stories ready only after the last port patch is cut.
- Lead: tell issues 2032 and 2033 what shipped.

The v0.49.0 retro and cut wait on all three children of after-ports, not on this one alone, so they are not this epic's: the release arm names v0.49.0 once the stage's epics are done, as for any minor. You go through its retro with the lead then.
