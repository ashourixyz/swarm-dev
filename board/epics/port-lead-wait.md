---
status: active
hld: 2026-11-18-swarm-dev-v0-32-go-rewrite
depends_on: [readers-exit, port-wait-agent, port-reconcile, port-merge, reread-port-lead-wait]
---

# `wait --lead` is Go: its loop, its locks, and what it starts itself

Stage 3 of the [v0.32 Go rewrite HLD](../hld/2026-11-18-swarm-dev-v0-32-go-rewrite.md).

**Done when:** wait_lead and its loop are gone from bash (bin/lib/lifecycle.sh:5072-5346), with what it starts: the detached fix-main run, a review agent's next try and the resend of an unsent brief (main_red_fix, review_restart, resend_pass). The `_` name port-wait-agent left for it is gone. On every case of tests/wait_lead_test.sh, lead_handler_test.sh and unsent_brief_test.sh, and on the differential fixtures, it prints the same lines and ends the same way: `timeout:` exit 1, `replaced:` exit 143, `wait-failed: exit <rc>`. An old session's bash wait --lead and a new Go one still replace each other under lead_lock and pid_lock. A `no-review:` line still says `(started N of 3)`.

**Out of scope:**
- The lead's queue, already Go (port-lead-queue-prs, port-lead-queue-agents)
- The four folded items (lead-wait-fixes)
- hooks/lead-stop.sh (port-hooks)
- Any new line

**Constraints:**
- Port rules P1 to P6 and P8.
- It starts review agents, step-ups and the close of an idle pane as commands through swarm.sh (`review-agent`, `_step-up`, `_close-when-idle`; bin/lib/lifecycle.sh:4359), whichever side they run on.
- The fix-main run it starts is port-reconcile's, and a resend goes through tell: it depends on port-reconcile, which depends on port-tell.
- lead_lock and pid_lock (bin/lib/lifecycle.sh:5159,5236) are taken the same way.
- Every line names its exit, and docs/reference-lead.md § The lead lists every line.
- Port rules P13 and P14.

**Checks before every stage:**
- On a merge conflict in a list file (docs/port/*.tsv, tests/speed_list.txt, tests/nopy_list.txt), keep both sides.
- A comparison test that runs bash or Python the plan deletes records its outputs as Go testdata, or skips once it is gone.

**Planned ahead (2026-12-06):** the user asked to plan this epic before the epics it waits on land. Every story is blocked on them as well as its own dependencies.

**Re-read (2026-12-23):** the stories were re-read against main at df2b5b465 (reread-port-lead-wait). 0 kept, 0 dropped, 16 re-scoped. The plan was written at c82543c22 (#1431). Every bin/lib line it cited has moved, and every bash function it cites is still bash on main, so none is dropped. The epic's own plan lines above no longer resolve: on main wait_lead is bin/lib/lifecycle.sh:1799, lead_lock :1726 and pid_lock :1643. What changed since the plan, each now in its story:
- the drive (drive-wire): each poll first runs a tick of the drive, and SWARM_LEAD_DRIVE is checked with the other settings (lead_drive, bin/lib/lifecycle.sh:1747-1755): lw-loop-go, lw-wire, lw-differential, lw-switch.
- the heads pass reads the review-bot threads (`_lead-pr-threads`) and the merge queue's dropped PRs (queue_dropped_read), and the tell strays are one step (`_tell-strays`): lw-loop-go, lw-wire, lw-switch.
- the replaced: and wait-failed: lines reach the run's own stdout from any step (lead_say, #2630): lw-loop-go, lw-switch.
- the link: iface.Mover's MoveNew (#2393) does pid_lock's ln and rm, so lw-link-signal adds no Linker: lw-link-signal, lw-pidlock-go, lw-pidlock-switch, lw-wire.
- the box check sits in wiring (cmd/swarm/resend_box.go), so lw-resend-go moves it into internal/resend, for one copy.
- wait_command is gone (port-wait-agent). The lead form's argv rules are wait_lead_form's (bin/lib/lifecycle.sh:3407-3420). The `_` name of the Done when is the dispatch line (bin/swarm.sh:621-623, :634), which port-wait-agent kept in place of a `_wait` arm: lw-wire, lw-switch.
- `_fix-main`, key_reds, the usage estimate, the resend box and rows, resend_busy, unsent_lines and review_restart_try run in the binary now: lw-fix-run-go, lw-resend-go and lw-switch say where each one runs.
- touches missed tests/ files that a port story changes. Most are outside checks and stubs of entries the loop will call in-process after lw-switch: lw-tests-outside, lw-pidlock-switch, lw-resend-go, lw-switch.

The gate's points: lw-ps-bounds stays, as a loop exception (fix: true, now with loop: true: a hung ps hangs the lead's own loop), with its allow entry in touches in case the run shows a difference. lw-pidlock-switch needs no edge on reliability, which finished on 2026-12-15 (#2189) and left pid_lock, upgrade_holder and upgrade_lock as the plan read them; upg-switch already depends on lw-pidlock-switch and lw-switch. No depends_on line changed. merge, reconcile, review-agent and step-up in Go change nothing here: the loop starts or finds each as `swarm.sh <name>`, which binary_exec keeps in ps (bin/lib/binary.sh:460-467). The shared poll cache is read by watch alone (cmd/swarm/watch.go:383).

Carve-out: no story touches internal/guard, internal/merge, internal/release, internal/agentenv or hooks/merge-guard.sh, or names env:.

Re-checks in this gate's scope. The lead reads each story against main once its upstream merges:
- lw-signals-starts, on codex-review-go (port-conduct, blocked): both edit AGENTS.md's Go layers sentence on signals.go.

**Decided by the lead (2026-12-07), as the plan proposed; the user may overrule any of these:**
- the Done when keeps every case of tests/unsent_brief_test.sh, but lw-switch retires its python3 crash check. resend-site-binary moves that lever onto `_resend-box`; once the Go calls the box check in-process, the lever has nothing to crash. lw-resend-go's Go tests hold the rule (a failed read writes <pane>.fail and sends no Enter). The user agrees, or names a check to keep.
- mainfix-go, mainfix-fixtures and mainfix-switch are in .swarm/port-reconcile/lead.json but still not on the board (checked 2026-12-07), and seven board stories name mainfix-switch. This plan needs none of them directly: lw-fix-run-go starts `bash <home>/bin/swarm.sh _fix-main` whichever side runs it, and reads only its log's last-line formats. The lead files the three stories as mainfix-go, mainfix-fixtures and mainfix-switch: the fix-main- prefix is the swarm's own, git-ignored in the main checkout.
- the epic's depends_on lists readers-exit, port-wait-agent and port-reconcile. Stories here also rely on port-wait-pr (wait-pr-frame-exit, bridge-deadline, gh-rate-go, exec-swarm-name), port-conduct (conduct-names-go, codex-stop-go, codex-review-go), port-review-agent (review-rounds-go, for lw-switch), port-close (close-fields-go's agentnames.Cut, for lw-lines-go) and port-lead-queue-agents (the lqa-* stories). Recommended: add those not already upstream of readers-exit to the epic's depends_on. port-step-up drops out: lw-tests-outside no longer depends on its stories. Each story keeps its own edges.
- poll_ps's, main_red_fix's and lead_holder's ps reads have no time bound, and ProcessesWide needs one (10 s). lw-ps-bounds (fix: true) adds it in bash first, as wait-agent-call-bounds does for wait. A cut lead_holder read then names no holder, as a failed ps does today, and lead_gone's 51 reads each start one more perl until lw-pidlock-switch, which the PR times and quotes. Accept, or drop lw-ps-bounds and say which bound the Go passes.
- after lw-switch, the `_` entries that only the bash loop called have no caller: `_resend-rows` (on main), `_resend-box`, `_rate-backoff`, `_tell-strays`, `_resend-busy`, `_review-restart-try`, `_unsent-lines`, `_lead-queue`, and the prqueue entries lead_wake ran. Removing them is outside the Done when, and a fourth story in the chain would make it 4 deep. Recommended: a later story after lw-switch, or bash-retired.

**Your part:**
- Carve-out (HLD:480-485): none. No story here touches the guard, merge or the release gates, or names env:.
- Lead: shared step L2 (below): cut patches to the prerelease ref as ports merge, and roll back by the ref if the swarm stalls.

**Areas:**
- internal/ (lead wait)
- bin/lib/lifecycle.sh (main_red_fix, review_restart_try to review_restart, poll_ps to resend_pass, lead_wake to wait_lead)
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
