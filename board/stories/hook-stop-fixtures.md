---
kind: code
status: blocked
epic: port-hooks
port: true
depends_on: [lead-project-go, readers-exit, port-guard, lead-wait-fixes, port-board-pr, port-board-writers]
needs: lead-project-go: lead_project's wrapper form of hooks/lead-session.sh, which the plugin copy runs with SWARMDEV_BIN.; the epics this one waits on (readers-exit, port-guard, lead-wait-fixes, port-board-pr, port-board-writers): this epic is planned ahead of them, so every story waits until they land
touches: [tests/diff_fixtures_lead_stop.sh]
estimate_lines: 220
easy: false
---

# Body fixtures cover each step the stop hook blocks or allows, and the lookups it skips

Needs lead-project-go: lead_project's wrapper form of hooks/lead-session.sh, which the fixtures' plugin copy runs with SWARMDEV_BIN set to the tree's own binary. Tests only, on the bash (P2 step 1). New tests/diff_fixtures_lead_stop.sh: body fixtures that run the tree's hooks/lead-stop.sh from a plugin copy (hooks/, bin/lib/binary.sh and .claude-plugin/plugin.json copied) whose bin/swarm.sh is a stub answering `_step`, `config lead_stop` and `config board_dir`, as tests/lead_stop_test.sh:29-41 does. So neither tree runs swarm.sh's frame, whose awk is port-frame's (P13). The stub logs each call it gets. One fixture blocks on each step kind started() names (hooks/lead-stop.sh:248-259: plan-epic, plan-hld, hld, story, resume, conduct, collect). One allows each kind once started: a parsing critic.json newer than the epic, a commit on board/plan-<hld> past origin's default, the _board-finish worktree, a backlog report newer than the board, a `not started:` line, a live conduct agent. Then lead_stop off, stop_hook_active true, a step reused from .swarm/lead/stop-step, and a _step that fails. Then the lookups the hook skips (codex): collect, hld and an already-drafted plan, each once with `config board_dir` failing and once with a herdr stub that fails, each giving the same verdict as with both working, and the stub log showing no call the step does not need. Each names `herdr agent list` in FX_CALLS where it reads the list, and prints the events.tsv line it left (tests/diff_run.sh masks the time). Fixtures print with builtins only.

**Done when:**
- (1) tests/diff_run.sh --base <base> HEAD is clean on every fixture in tests/diff_fixtures_lead_stop.sh. (2) On a worktree copy without .git: a copy of the hook whose collect arm returns 0 makes the collect fixture differ; one that reads board_dir before started() makes the collect fixture with board_dir failing differ; one that reads herdr's list for hld makes that fixture's calls differ. The PR quotes the lines. (3) scripts/select-tests.sh --run passes.
