---
kind: code
status: ready
fix: true
touches: [tests/diff_fixtures_ci_gate.sh:diff_ci_gate_bin, tests/diff_fixtures_grants.sh:grants_tree_bin, tests/diff_fixtures_merge_rule.sh:merge_rule_bin, tests/diff_fixtures_plugin.sh:reader_plugin_bin, tests/diff_fixtures_next.sh:nxf_body, tests/diff_fixtures_state.sh:state_body, tests/diff_fixtures_retro_cmd.sh:rc_bin]
estimate_lines: 80
---

# Diff-run fixtures build no binary on a tree that has no bin/lib/binary.sh

Found in the v0.47.0 retro, from stage2-exit's step 3. The stage-2 differential run on v0.46.0 (https://github.com/ashourixyz/swarm-dev/actions/runs/49084999189, job diff-run-repeat) compares v0.31.2 with v0.46.0. It exited 2 because 21 of its 797 fixtures failed to build on the v0.31.2 tree: each sources bin/lib/binary.sh, which v0.31.2 lacks (it came in https://github.com/ashourixyz/swarm-dev/pull/1096). stage2-exit says a run that errored holds the exit, so this blocks the stage-2 exit whatever else the run shows.

Other fixtures already handle such a tree: `fx_base_body` runs `true` when `bin/ported/_base` is missing (tests/diff_fixtures_base.sh:73), and `idle_agent` builds nothing on a tree with no bin/lib/binary.sh (tests/diff_fixtures_hook_idle.sh:15-23).

Change: give the helpers that build the binary the same guard, so on a tree with no bin/lib/binary.sh they build nothing and the fixture runs that tree's bash. The helpers and their fixtures:
- `diff_ci_gate_bin` (tests/diff_fixtures_ci_gate.sh:167-172): ci_gate_cases_1_body to ci_gate_cases_6_body, ci_gate_poll_cache_body.
- `grants_tree_bin` (tests/diff_fixtures_grants.sh:120-125): grants_norepo_own_dir.
- `merge_rule_bin`: merge_readers_norepo, merge_rule_body.
- `reader_plugin_bin` (tests/diff_fixtures_plugin.sh:19-24): reader_contents_body, reader_epicguard_body, the three reader_plugin_merge fixtures, and state_body's old-tree branch (tests/diff_fixtures_state.sh:33-39).
- `nxf_body`: next_body, step_body, status_body.
- `rc_bin`, which retro_body and retro_writer call before their `bin/ported/retro` check (tests/diff_fixtures_retro_cmd.sh:175).

This changes only tests/. It makes no fixture's output on a tree that has the binary any different.

**Done when:**
- (1) `tests/diff_run.sh --stage 2 <a v0.31.2 worktree> <this tree>`, run on the 21 fixtures named above, prints no BUILD-FAIL line for any of them; the PR quotes the run's lines for them.
- (2) The PR-mode diff-run job on this PR passes, so no fixture changed on trees that have the binary.
- (3) Break one guard (drop it from `reader_plugin_bin`) and run (1) again on reader_plugin_merge: it prints BUILD-FAIL again; the PR quotes that line.
- (4) scripts/select-tests.sh --run passes.
