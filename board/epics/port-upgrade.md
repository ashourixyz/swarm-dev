---
status: active
hld: 2026-11-18-swarm-dev-v0-32-go-rewrite
depends_on: [readers-exit, port-step-up, port-conduct, port-review-agent, port-lead-wait, port-wait-pr, reread-port-upgrade]
---

# upgrade is Go: it moves running agents onto a new version

Stage 3 of the [v0.32 Go rewrite HLD](../hld/2026-11-18-swarm-dev-v0-32-go-rewrite.md).

**Done when:** upgrade has its marker, and upgrade_agents to past_target are gone (bin/lib/lifecycle.sh:5346-6319). On every case of tests/upgrade_test.sh it moves, holds or skips the same agents with the same lines, detached and with --foreground. It moves agents while an old bash session and a new Go session share .swarm/, under upgrade_lock. The new version's binary is there before any moved agent's first command. The lead has run one upgrade on the prerelease and every agent came back.

**Out of scope:**
- merge --release's own steps (port-release, port-merge)
- Changing which agents an upgrade moves or holds

**Constraints:**
- Port rules P1 to P6 and P8.
- Locks: upgrade_lock at bin/lib/lifecycle.sh:5504 and pid_lock at :5159.
- upgrade is how the lead's agents reach each patch: a bad port strands running agents. docs/lead-by-hand.md keeps the by-hand steps.
- tests/upgrade_test.sh (939 lines) reads the plugin cache's layout, which now also holds the binary and may sit under swarm-dev-pre.
- It restarts builders, review agents and conductors, so it follows their ports.
- About 975 lines: four port stories after one tests-only story.
- Port rules P13 and P14.

**Checks before every stage:**
- On a merge conflict in a list file (docs/port/*.tsv, tests/speed_list.txt, tests/nopy_list.txt), keep both sides.
- A comparison test that runs bash or Python the plan deletes records its outputs as Go testdata, or skips once it is gone.

**Planned ahead (2026-12-06):** the user asked to plan this epic before the epics it waits on land. Every story is blocked on them as well as its own dependencies.

**Re-read (2026-12-24):** the stories were re-read against main at bd09e38f8 (reread-port-upgrade). 0 kept, 0 dropped, 25 re-scoped. The plan was written at 2ee78dbc4, its lines read at dfcc334cc. upgrade-gaps (#1425) merged before the plan landed. Every line the plan cited has moved, and each story ports or tests bash that main still runs, so none is dropped. upgrade is now bin/lib/lifecycle.sh:914-2491 with pid_lock at :897-910, about 1,580 lines where the plan counted about 975. past_target is gone with port-wait-agent's wait, upgrade_lock is at :1381, and tests/upgrade_test.sh is 641 lines. Twenty-one commits changed upgrade's bash since the plan, and only #1662's and #1669's flake fixes had been folded in (#2048). What changed, each now in its story:
- what changed since the agents' version and the scar review, printed before `will move:` (#1622, #1711): upg-list-go, upg-detach-go, upg-diff-fixtures, upg-body-nopy, upg-wire.
- bounded list reads, SWARM_UPGRADE_READ_MS, and `will move:` before the closed check (#1724): upg-state-go, upg-list-go, upg-diff-fixtures, upg-wire. The closed check's core is Go (internal/upgradeclosed's Check), so upg-closed-go ports what bash runs around it.
- the round's stories table, the unanswered bound and the at-once `moved:` line (#1814, internal/upgraderound): upg-list-go, upg-record-go, upg-ask-go, upg-round-go, upg-fresh-go.
- agents whose story or epic left the board (#1883): upg-list-go, upg-record-go, upg-diff-fixtures.
- the merge holds (#2020, #2111), which reliability shipped: upg-hold-go, upg-round-go, upg-diff-fixtures.
- the run's own halt read and the reap (#1662, #1669): upg-run-go, upg-guard.
- now one binary_run line each: pid_lock and upgrade_holder (#2767), turn_over, recorded_current, the resume start (#2340), restart's check (#2735), upgrade_status's `_old-version` line (#1629): upg-run-go, upg-state-go, upg-one-go, upg-fresh-go, upg-status-entry, upg-switch. upg-switch also deletes the five entries only the bash upgrade calls.
- merge --release's upgrade is Go (#2363), so no SWARM_HOME prefix is left to keep out: upg-path-entry, upg-switch.
- the runner's Ctx field is the plan's Stop (#2013), and bridgeStart's session form ignores INT (bridgeNohup): upg-runner-ctx, upg-signals.
- a read-only command is a file of its own: upg-guard, upg-tell-fills, upg-switch.
- P3 copies on main: internal/upgradeclosed's agents.tsv reader and Sid, and bridgeWithin's group end: upg-agents-log-go, upg-state-go, upg-guard.
- tests that read the bash run's own folder (upgrade_detached_test.sh:110-123, upgrade_backlog_test.sh:138-142, upgrade_merge_hold_test.sh:96-109), which the Go keeps in memory: upg-tests-first and upg-hold-go rewrite them to read from outside first. upg-tell-fills also names the three body fixtures that stub `_upgrade-state`.

The gate's fixes: upg-hold-go carries upgrade_merging (bin/lib/lifecycle.sh:1924-1940, called from upgrade_round at :1466-1469), with tests/upgrade_backlog_test.sh in its touches and its Done when line. upg-switch deletes the merge holds reliability shipped in lifecycle.sh's upgrade code; reliability finished on 2026-12-15, so no open story shares those lines and no depends_on is added. No depends_on line changed. The detached worker runs in its caller's folder, as `nohup python3 ... &` does today; in the field the upgrade failed twice when that folder had been removed (getcwd errors, then `its state read gave no answer`). upg-signals and upg-detach-go note it, and no story changes it.

Carve-out: no story touches internal/guard, internal/merge, internal/release, internal/agentenv or hooks/merge-guard.sh, or names env:. upg-hold-go reads the merge claims as bash does, and does not call internal/merge.

Re-checks: none waits on an upstream story. Every external entry in the stories' depends_on, and every epic in this one's, has left the board. frame-stop-go (port-frame) waits on upg-signals and names upgradeSignals, so that name stays.

**Decided by the lead (2026-12-07), as the plan proposed; the user may overrule any of these:**
- upgrade-gaps (https://github.com/ashourixyz/swarm-dev/pull/1425, open, fix: true) rewrites the code this epic ports. It also changes which agents an upgrade moves (a no-session builder restarts fresh through swarm.sh restart, and a `will move:` line is added), which the epic puts out of scope. The plan makes the port stories depend on it, so they port its merged form. If you close it instead, drop board/stories/upgrade-gaps.md and the edge goes. If it merges, upg-one-go starts `swarm.sh restart` as a child, and upg-wire must keep that child stoppable both by a stop and by a KILL of the worker's group.

**Your part:**
- Carve-out (HLD:480-485): none. No story here touches the guard, merge or the release gates, or names env:.
- Lead: shared step L2 (below): cut patches to the prerelease ref as ports merge, and roll back by the ref if the swarm stalls.
- Lead: run one upgrade by hand on the prerelease before port-guard starts.

**Areas:**
- internal/ (upgrade)
- bin/lib/lifecycle.sh (upgrade_agents to past_target)
- bin/ (marker file)
- tests/
- docs/lead-by-hand.md
- docs/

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
