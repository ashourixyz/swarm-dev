---
status: active
hld: 2026-11-18-swarm-dev-v0-32-go-rewrite
depends_on: [foundation-exit, port-lead-queue-agents]
---

# status, where and swarms are Go

Stage 2 of the [v0.32 Go rewrite HLD](../hld/2026-11-18-swarm-dev-v0-32-go-rewrite.md).

**Done when:** Each of the three has its marker and its bash is gone (status_report at bin/lib/merge.sh:3659 with the stacked-build lines before it, agent_where at bin/lib/agents.sh:2975, swarms at bin/lib/dash.sh:814). `status` and `status --all` print the same on the fixtures, the time-limit and section-budget cases among them (differential run clean). CI's speed fixture shows status no slower than its bash. The harness shows none of the three starts python3, awk, sed or perl.

**Out of scope:**
- The lead's queue, already Go (port-lead-queue-agents)
- dash, which is deleted in stage 1 (delete-dash), not ported
- tidy (port-close)
- Making status faster (HLD:90; open question 2 is for v0.33)

**Constraints:**
- Port rules P1 to P6 and P8.
- status reads herdr through the agent runner interface and gh through the code host.
- status appends one row to .swarm/run-times.tsv through the frame's `timed`, which stays bash (bin/swarm.sh:753).
- Port rules P13 and P14.

**Checks before every stage:**
- On a merge conflict in a list file (docs/port/*.tsv, tests/speed_list.txt, tests/nopy_list.txt), keep both sides.
- A comparison test that runs bash or Python the plan deletes records its outputs as Go testdata, or skips once it is gone.

**Planned ahead (2026-12-06):** the user asked to plan this epic before the epics it waits on land. Every story is blocked on them as well as its own dependencies.

**Decided by the lead (2026-12-07), as the plan proposed; the user may overrule any of these:**
- this epic is planned ahead of its dependencies (foundation-exit, port-lead-queue-agents) and the epics before them, on the user's say-so (2026-12-04, again 2026-12-06). Every story is written blocked on them, so nothing builds before they land. helpers-panes and port-reports are not in this epic's dependency chain, so each story names the stories it uses from them by slug.
- the Done when says each command's bash is gone. Four rules stay as one binary_run line each, because bash left behind still calls them (P3). stacked_parents stays for review_stack_note (bin/lib/build.sh:1426) and handover_brief (bin/lib/lifecycle.sh:1472). fetch_branch and ref_in stay for fix_ancestry, fix_superseded, release_base and release_parent. path_hash stays for project_label, epic_workspace and conductor_name. within, report_read, report_wrappers and report_herdr stay too, for next-arms' `_next-reads` and lqa-arms' `_lead-reads`. The user agrees, or names what else must go.
- two stories change behaviour on purpose, each its own fix: true story ahead of its port, so every port stays port: true (critic). refs-bound bounds fetch_branch's fetch and ls-remote outside a report and ref_in's merge-base always, at REF_READ_WAIT (60 s). A fetch cut there still asks ls-remote, as any failed fetch does, so the wait is at most twice the bound. where-bound bounds where's four herdr lists at WHERE_HERDR_WAIT (10 s, as lead-session-go's HERDR_LIST_SECONDS). A git or herdr that hangs past the bound now fails where it used to wait. The ports need a bound, since iface.Repo takes only a positive one and every herdr start needs a deadline. The user agrees, or names other bounds.
- the constraint 'status reads herdr through the agent runner and gh through the code host' holds for status's own reads. Reads whose Go is stage 3's stay bash, as kinds of next-arms' `_next-reads` arm (status-read-kinds) or another epic's bridge: pane_check (wait-agent-pane-wire), builder_state (overlap-go), upgrade_status (port-upgrade), `claude agents --json` (lqa-arms' claude-agents kind; wait-adapters' ClaudeAgents) and own panes (next-arms' report kind; agent-field-go's OwnPanes). where takes own panes the same way (codex). Stage 3 waits on readers-exit, which waits on this epic, so this epic cannot wait for those stories. The user agrees, or moves those ports into stage 2.
- the Done when says the harness shows none of the three starts python3, awk, sed or perl. The body fixtures stop at the bridge: a stub plugin root answers `_next-reads` and `_lead-reads` with fixed lines, as next-body-nopy builds it (P13 covers the ported body). The bridged bash still starts python3 and perl until stage 3 ports it.

**Your part:**
- Carve-out (HLD:480-485): none. status_report sits in bin/lib/merge.sh but is no part of `merge`.
- Lead: shared step L2 (below): cut patches to the prerelease ref as ports merge, and roll back by the ref if the swarm stalls.

**Areas:**
- internal/ (status, where, swarms)
- bin/lib/merge.sh (ref_in to stacked_on)
- bin/lib/agents.sh (agent_where, agent_where_in)
- bin/lib/dash.sh (swarms, swarms_read)
- bin/ (marker files)
- tests/
- docs/

**Shared rules cited above:**
- L2: Lead: cut a v0.32.x patch to the prerelease ref as ports merge (HLD:307). If the swarm stalls, revert or fix the port on main, move the ref back and restart the sessions (HLD:433-436). After each patch, and before and after each stable move, the lead checks that stable and prerelease point at their expected tags: the lead and every agent share one gh login, so the ruleset cannot tell an agent's push from the lead's.
- P1: No stage: line. Every story is port: true, fix: true or tests-only. Anything else merged after v0.32.0 makes `next` ask for a minor (bin/lib/board.sh:477), and the freeze forbids it (HLD:345-348).
- P2: The six port steps (HLD:250-262). A tests-only PR first rewrites the inside-reaching tests to drive swarm.sh from outside, passes on the bash, and shows each rewritten check can fail. The port PR then adds the Go, deletes the bash and Python it replaces, adds the command's marker file, repeats the mutation proofs on the Go, corrects every doc line that names a deleted file, and shows a clean differential run against the tree just before.
- P3: One copy of each rule (goal 3). When bash left behind still calls a ported rule, that bash runs the binary for it in the same PR, through a `_` entry.
- P4: The Go takes the same lock files the same way and writes the same file formats (HLD:337-338,447-449). While any bash caller of a lock is left, a test has the bash hold it while the Go waits, and the reverse.
- P5: Rules packages reach herdr, gh, git and files only through the four interfaces, and time through the clock (go-layers). Every gh, herdr and git call keeps its time bound. SWARM_FORBID_PROJECT is refused (bin/swarm.sh:201-211).
- P6: The reviewer reads the deleted bash against the Go, rule by rule, with the inventory as the checklist (HLD:261-262; rules.md:13).
- P8: The file lists shrink with the files: the shellcheck list (Makefile:37; .github/workflows/ci.yml:41; AGENTS.md), py_compile (ci.yml:44), LINT_FILES (Makefile:47) and scripts/test-map.tsv's rows.
- P13: A port's check that it starts no python3, awk, sed, perl or curl covers the ported body. The frame's own starts, such as the awk that checks SWARM_SLEEP_SCALE (bin/swarm.sh:120), are port-frame's, and the full check with a failing python3 on PATH is bash-retired's.
- P14: Any story, in any stage, that changes output on purpose adds its entry to its stage's allow list in its own PR, citing the story and the exact lines. port-checks writes the entries for the stories that merged before the list existed, ship-gates' two at least.
