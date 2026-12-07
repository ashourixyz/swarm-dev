---
status: active
hld: 2026-11-18-swarm-dev-v0-32-go-rewrite
depends_on: [foundation-exit, board-store, helpers-shared, helpers-ci-gate, helpers-dropped-lines, helpers-flow-queues, helpers-panes, helpers-reports, helpers-flow-reviews, port-board-readers, port-reports, port-release-gates, port-next, port-lead-queue-prs, port-lead-queue-agents, port-status]
---

# Stage 2 ends

The user has run the Go helpers and readers on their machines, the stable ref moves to them, and stage 3 can be planned.

Stage 2 of the [v0.32 Go rewrite HLD](../hld/2026-11-18-swarm-dev-v0-32-go-rewrite.md).

**Done when:** No .py file is left under bin/lib, no inline `python3 -c` site imports a helper, and the 18 reader commands have markers. The exit story records the differential run against v0.31.2 with each difference named (the fix: true stories', and the allow lists of stages 1 and 2), CI's wall time and process starts per command before and after, and the lines of bash and Python and the python3 start sites left. The user has run it on both Macs, agreed stage 2's allow list and said go. The stable ref is on the stage's last v0.32.x, and the second Mac, back on swarm-dev@swarm-dev, updated to it and ran `swarm.sh status`. Until the exit story and this epic had left the board, `swarm.sh next` offered no stage 3 epic for planning; after, it does.

**Out of scope:**
- Fixing what the exit finds: each is a new fix: true story
- Any stage 3 work

**Constraints:**
- No stage: line.
- Exit rules X1 to X4 (shared_constraints.exit).
- Only v0.32.0 has a retro, so this is where the user looks before the loop is ported (HLD:437-438).
- The 18 are the HLD's 13 readers and base, lessons, cost, review-yield and features (contradiction 8).
- The patch that stable moves to passed the widened patch gate.
- Rollback is the ref moved back and the sessions restarted (HLD:198-199).

**Checks before every stage:**
- On a merge conflict in a list file (docs/port/*.tsv, tests/speed_list.txt, tests/nopy_list.txt), keep both sides.
- A comparison test that runs bash or Python the plan deletes records its outputs as Go testdata, or skips once it is gone.

**Planned ahead (2026-12-06):** the user asked to plan this epic before the epics it waits on land. Every story is blocked on them as well as its own dependencies.

**Decided by the lead (2026-12-07), as the plan proposed; the user may overrule any of these:**
- 'No .py file is left under bin/lib' cannot be met by the board as planned. No story deletes any of the five shared modules; each goes with its last docs/port/copies.tsv row. report: 3 test importers (flow_test, log_finding_test, model_fit_test); flowr-tests-model-fit keeps model_fit_test's report.rework_of import on purpose (board/stories/flowr-tests-model-fit.md:15), and flow-port and oosf-tests-outside name no report row. gh_cache: tests/flow_test.sh, and report.py imports it. clock: only .py importers, but report.py and gh_cache.py are two of them (bin/lib/report.py:2). So report, gh_cache and clock stay together. events_outcome: 20 test importers; 7 are in no story's touches (codex_rate_limit, codex_retry, escalate_triggers, merge_guard, reconcile_pull, test_file_timeout, wait_pr_deadline) and 8 only in stage-3 stories (codex_test, codex_unavailable_fixture, fallback_reviewer: port-conduct; events_tail_agents: port-tell and port-wait-agent; intervene: port-board-writers; lead_stop: port-agent-starts; merge_rules_gates: port-merge-base; tell_blocked: port-tell). touches_rows: next-switch keeps its library for flow_model_fit.py and flow_predictions.py (board/stories/next-switch.md:19), which helpers-flow-reviews ports; 3 of its 4 test importers (concurrency_check_test, idle_ready_test, diff_fixtures_touches_rows) are in no story's touches, and no story's touches names bin/lib/board.sh:idle_now, which runs it by path. The HLD's exception 3 (HLD:284-287) keeps a shared copy until its last Python importer is ported. Choose: (a, recommended) the Done when becomes 'no .py under bin/lib but the shared modules docs/port/copies.tsv still lists', each recorded with its importers' owners and agreed at the go (step 6); or (b) stories in the stage-2 epics move those tests off the modules, reusing those epics' Go packages, before the exit. This epic cannot hold (b) under X1. Done when (3) is written for (a).
- 'the stage's last v0.32.x' (the epic and X4) and 'the patch that stable moves to passed the widened patch gate' are stale. .claude-plugin/plugin.json is at 0.38.0, and stable and prerelease are both on e71b6e28, which is v0.38.0. Stage 2 has shipped as minors with retros v0.33.0 to v0.38.0 since the v0.32.1 patch was refused on 2026-12-04 (board/retros/v0.33.0.md:12). The story names the tag the lead cuts at the exit and checks the gate that release passed: the patch gate for a patch, the retro gate for a minor. Agree this reading.
- the epic's last Done when line ('until the exit story and this epic had left the board, next offered no stage 3 epic for planning; after, it does') does not fit the board or the code. Stage 3 was planned ahead on the user's say-so: 16 of the 21 epics that wait on readers-exit have stories, every one blocked with readers-exit in its depends_on, and the 5 with none (port-guard, port-hooks, lead-wait-fixes, port-upgrade, loop-exit) each also wait on stage-3 epics with open stories. And next readies nothing: swarm.sh unblock does (bin/lib/board.sh:3094-3118). The story checks events.tsv's unblock lines before the finish PRs, and unblock's and next's output after readers-exit's finish PR merges, in that PR's body, since the story's file is gone by then.
- the HLD allows only the differences the fix: true stories made and the stage's allow entries (HLD:63-68), and no command slower than its bash (HLD:80). At stage 1 the user's go (2026-11-24) accepted 2 fixtures marked not explained and 2 stale allow entries. This story holds the exit on each such item unless the go waives it by name (step 4).
- at stage 1 the user waived the second-Mac trial in their go (stage1-exit, 2026-11-24). This story writes X4's second-Mac steps in full. Skipping them again is the user's call at the go.

**Your part:**
- Lead: record the differential run, the speed figures and the three counts in the exit story.
- You switch the second Mac to swarm-dev@swarm-dev-pre for the trial, uninstalling swarm-dev@swarm-dev (HLD:70-73).
- You run the version on both Macs, read the figures, agree stage 2's allow list, and say go: the story's You: step.
- Lead: move the stable ref after your go.
- You switch the second Mac back to swarm-dev@swarm-dev, uninstalling swarm-dev@swarm-dev-pre, and check that it updates.
- Lead: finish the exit story and then this epic (`swarm.sh finish`, a board PR each). Stage 3 is planned only after both have merged.
- Lead and you: after each update, run `swarm.sh version` once before other work.
- Carve-out (HLD:480-485): none. The one story is kind: lead.

**Areas:**
- board/ (exit story)
- the stable ref
- the second Mac

**Shared rules cited above:**
- X1: One kind: lead story, with no PR and no after: line (HLD:352,359-360). The lead's steps around the user's go are steps of that story, or `next`'s own (the retro, the release), never stories of their own. The lead quotes the user's go, with its date, in the PR that finishes the story.
- X4: The order at an exit. (1) Every other epic of the stage has left the board, so no PR of the stage is still open. (2) The lead cuts the stage's last v0.32.x and reads the figures on that tag, then records them in the story. (3) The second Mac switches to swarm-dev@swarm-dev-pre: add `<repo>#pre-marketplace` if it is not there, install swarm-dev@swarm-dev-pre, uninstall swarm-dev@swarm-dev, restart its sessions. (4) The user runs the version on both Macs, agrees the stage's allow list and says go. (5) The second Mac switches back right after the go, before stable moves: install swarm-dev@swarm-dev, uninstall swarm-dev@swarm-dev-pre, restart its sessions. That installs the old stable. (6) The lead moves stable to the tag of step 2 and checks that stable and prerelease point where they should. (7) The second Mac updates with no other step, which checks that stable updates work. (8) The lead finishes the story and the epic. If the update on stable fails, the exit stays open and the fix is a fix: true story.
