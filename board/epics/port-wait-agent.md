---
status: active
group: 1
hld: 2026-11-18-swarm-dev-v0-32-go-rewrite
depends_on: [readers-exit, reread-port-wait-agent]
---

# `wait <agent>` is Go: the wait a conductor runs on a builder or a review agent, with the stall rule it reads

Stage 3 of the [v0.32 Go rewrite HLD](../hld/2026-11-18-swarm-dev-v0-32-go-rewrite.md).

**Done when:** `wait` has its marker, and wait_command, wait_agent, wait_conductor and settle are gone from bash (bin/lib/lifecycle.sh:6319; bin/lib/agents.sh:1584-1812,1849-2070). `wait --lead` still runs its bash, behind a `_` name, until port-lead-wait. On the fixtures of tests/epic_wait_test.sh, epic_wait_session_test.sh, wait_past_test.sh and nudge_idle_test.sh each form ends with the same line and exit code, a usage error included. The binary ends on the same signals with the same exit codes, and sleeps honour SWARM_SLEEP_SCALE. A nudge and an API-error resume are sent and logged as today. The harness shows it starts no python3, awk, sed or perl. On the lead's machine one story goes from start to merge with it.

**Out of scope:**
- wait --lead (port-lead-wait)
- wait-pr and watch (port-wait-pr)
- Changing any timeout, poll interval or the stall rule

**Constraints:**
- Port rules P1 to P6 and P8 (shared_constraints.port).
- `wait` has two forms that port in two epics. This port takes the name, as binary-wrapper's rule has it, and port-lead-wait removes the `_` name.
- A wait runs for hours in a pane. This is one of the first loop commands ported, and a bad port stalls conductors and review agents (HLD:433-436).
- It reads panes and sessions through the agent runner; the pane helpers are Go since helpers-panes.
- Port rules P13 and P14.

**Checks before every stage:**
- On a merge conflict in a list file (docs/port/*.tsv, tests/speed_list.txt, tests/nopy_list.txt), keep both sides.
- A comparison test that runs bash or Python the plan deletes records its outputs as Go testdata, or skips once it is gone.

**Planned ahead (2026-12-06):** the user asked to plan this epic before the epics it waits on land. Every story is blocked on them as well as its own dependencies.

**Re-read (2026-12-16), against main at f5cdfc9b:** 24 stories read, by order-reread-method's script pass (each cited bash line mapped from the plan's base, 1869bcbd, to its function on main, and each `touches` file and function checked), then by hand on what it flagged. Kept as they stand: 19. Re-scoped: 5, each for lines that moved and nothing else (wait-agent-call-bounds, wait-agent-is-builder, wait-agent-loop-go, wait-agent-signals-test, wait-agent-stall-wire). Dropped: 0, since every bash function this epic ports is still bash on main (only test_running and longest_child now hand their process read to the binary, as their dependencies planned). wait-agent-call-bounds stays a loop exception: fix: true and loop: true, bash in place, its allow entry now in touches, since a wait command is the swarm's own loop (AGENTS.md:106-108). wait-agent-is-builder's second lead caller moved: prompt_lines' Bedrock line has left bash, and the two callers are now `_lead-reads` (bin/lib/lifecycle.sh:3571) and manual_slug (:3739). No story touches the carve-out paths, so none waits on the user.

Re-checks: the lead reads each of these against main once its upstream merges, and fixes a stale line in a board PR: wait-agent-fixtures and wait-agent-form-fixtures on start-fixtures; wait-agent-lead-arm on wait-pr-frame-exit, tell-arms, tell-switch and review-rounds-go; wait-agent-switch on wait-pr-frame-exit, tell-arms, tell-switch, agent-field-go, stall-reads-arm, bridge-starts, deliver-prompt-go, prompt-reads-go, wait-adapters, free-name-go, start-agent-go, close-frame-fields, close-arms, close-switch, rate-backoff-entry, reconcile-arms, red-scan-switch, review-pass-go and watch-arms; wait-agent-stall-wire on tell-switch and stall-reads-arm; wait-agent-pane-check on agent-field-go, close-fields-go and frame-start-fields; wait-agent-pane-wire on agent-field-go; wait-agent-rules-go on close-fields-go; wait-agent-pane-stop on workspaces-go; wait-agent-runner on runner-calls-go.

**Decided by the lead (2026-12-06), as the plan proposed; the user may overrule any of these:**
- the epic depends_on lists only readers-exit, but stories here rely on 15 or more stories of four sibling epics that come after readers-exit: port-agent-starts, port-tell, port-close and port-wait-pr. Recommended: add the four to the epic's depends_on, as port-conduct.md does. Each story keeps its depends_on on the stories it uses.
- the epic puts timeouts out of scope, but some herdr, gh and git calls on wait's path have no bound in the bash, and the Go cannot port them unbounded: panes-runner-methods' ReadPane takes a bound, iface.Repo.Run refuses one that is not positive, and internal/layers fails a herdr or gh start with no deadline unless its line says why. Adding a bound changes behaviour on purpose, so it is its own fix: true story, wait-agent-call-bounds, in bash first, and the Go stories take each bound as a parameter. Recommended values: 10 s for each herdr read or send and on top of herdr agent wait's own --timeout, 30 s for each gh call (PAST_GH_WAIT's value), 10 s for each git read. A cut call reads as the failure its caller already handles, so only a call that hangs today changes. If you decline it, drop wait-agent-call-bounds and say which bound each Go call takes.
- wait --lead stays on its bash through a dispatch line, not through the bridge (wait-agent-lead-arm). The epic says this port takes the name and wait --lead runs behind a `_` name, as cmd/swarm/bridge.go's rule has it. Through the bridge, the lead's own loop would run as a child of the Go: a TERM to the Go's pid would leave the bash child running, a newer run's KILL of LEAD_PID would need a signal decoder in cmd/swarm/signals.go to give 137, and lead_holder would need to find `swarm.sh _wait --lead` too. With the dispatch line the lead's process, command line, traps, USR1 and KILL are what they are today, and none of that is needed. So codex's signal-decoder finding and the critic's lead_holder points are met by removing the bridge rather than adding the decoder. port-lead-wait removes the dispatch line in place of a `_wait` arm. If you want the bridge, wait-agent-lead-arm takes back the `_wait` arm, lead_holder's grep and a signals.go decoder, and wait-agent-switch a relay of TERM, HUP and INT to the child.
- port-step-up's plan has stall-reads-arm (on the board, port-step-up) add a bash `_stall-reads` arm, and assumes this epic comes after it. This plan's Go `_stall-reads` entry keeps that name, so step-up-wire's bridge call works either way. wait-agent-stall-wire depends on stall-reads-arm and replaces its arm with the marker, keeping its READ_ONLY_COMMANDS word, so neither order leaves two copies. The wait loop keeps calling the ladder step through `_ladder-step`, which runs port-step-up's Go once that lands. Recommended: no epic order between the two beyond that one story edge. If you would rather this epic went first, drop stall-reads-arm and point step-up-wire at wait-agent-stall-wire.
- port-status and port-next land before this epic (readers-exit waits on both) and call pane_check (status_report, bin/lib/merge.sh:4636; docs/port/locks.tsv:65) and stop_kind (next, bin/lib/board.sh:846). port-next's draft plan (.swarm/port-next/lead.v1.json) bridges stop_kind through next-arms' `_stop-kind` arm, which wait-agent-pane-wire replaces with the Go entry under that name. port-status has no story for pane_check. Recommended: port-status bridges it the same way, through a `_pane-check` arm that wait-agent-pane-wire then replaces with its marker.

**Your part:**
- Carve-out (HLD:480-485): none. No story here touches the guard, merge or the release gates, or names env:.
- Lead: shared step L2 (below): cut patches to the prerelease ref as ports merge, and roll back by the ref if the swarm stalls.
- Lead: after the patch, watch one story go from start to merge on the prerelease before port-merge starts.

**Areas:**
- internal/ (wait, stall rule)
- bin/lib/lifecycle.sh (wait_command)
- bin/lib/agents.sh (agent_stalled to herdr_wait, settle to wait_conductor)
- bin/ (marker file)
- tests/
- docs/reference-lead.md

**Shared rules cited above:**
- L2: Lead: cut a v0.32.x patch to the prerelease ref as ports merge (HLD:307). If the swarm stalls, revert or fix the port on main, move the ref back and restart the sessions (HLD:433-436). After each patch, and before and after each stable move, the lead checks that stable and prerelease point at their expected tags: the lead and every agent share one gh login, so the ruleset cannot tell an agent's push from the lead's.
- P1: No stage: line. Every story is port: true, fix: true or tests-only. Anything else merged after v0.32.0 makes `next` ask for a minor (bin/lib/board.sh:477). A fix to code still in bash goes into the PR that ports it, by the rule of board/hld/2026-12-13-swarm-dev-v0-48-port-by-velocity-operator-merges.md § 2.
- P2: The six port steps (HLD:250-262). A tests-only PR first rewrites the inside-reaching tests to drive swarm.sh from outside, passes on the bash, and shows each rewritten check can fail. The port PR then adds the Go, deletes the bash and Python it replaces, adds the command's marker file, repeats the mutation proofs on the Go, corrects every doc line that names a deleted file, and shows a clean differential run against the tree just before.
- P3: One copy of each rule (goal 3). When bash left behind still calls a ported rule, that bash runs the binary for it in the same PR, through a `_` entry.
- P4: The Go takes the same lock files the same way and writes the same file formats (HLD:337-338,447-449). While any bash caller of a lock is left, a test has the bash hold it while the Go waits, and the reverse.
- P5: Rules packages reach herdr, gh, git and files only through the four interfaces, and time through the clock (go-layers). Every gh, herdr and git call keeps its time bound. SWARM_FORBID_PROJECT is refused (bin/swarm.sh:201-211).
- P6: The reviewer reads the deleted bash against the Go, rule by rule, with the inventory as the checklist (HLD:261-262; rules.md:13).
- P8: The file lists shrink with the files: the shellcheck list (Makefile:37; .github/workflows/ci.yml:41; AGENTS.md), py_compile (ci.yml:44), LINT_FILES (Makefile:47) and scripts/test-map.tsv's rows.
- P13: A port's check that it starts no python3, awk, sed, perl or curl covers the ported body. The frame's own starts, such as the awk that checks SWARM_SLEEP_SCALE (bin/swarm.sh:120), are port-frame's, and the full check with a failing python3 on PATH is bash-retired's.
- P14: Any story, in any stage, that changes output on purpose adds its entry to its stage's allow list in its own PR, citing the story and the exact lines. port-checks writes the entries for the stories that merged before the list existed, ship-gates' two at least.
