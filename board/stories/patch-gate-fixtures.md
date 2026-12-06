---
kind: code
status: blocked
epic: port-release-gates
port: true
depends_on: [port-board-readers]
needs: the epics this one waits on (port-board-readers): this epic is planned ahead of them, so every story waits until they land
touches: [tests/diff_fixtures_release_gates.sh:diff_gate_cached, tests/diff_fixtures_release_gates.sh:diff_gate_story_pr, tests/diff_fixtures_release_gates.sh:fx_gate_fix fixtures (fix: true, fix-main, decoy, fix: x, bot bumps, gh failing), tests/diff_fixtures_release_gates.sh:fx_gate_release_cached_fresh, tests/speed_list.txt:gate_next_fix_true line]
estimate_lines: 250
easy: false
---

# The differential run covers the patch gate's fix: true, fix-main, bot and fresh-read cases through next and merge --release, on the bash

Tests only, on the bash; needs no story of this epic. tests/diff_fixtures_release_gates.sh covers tests-only and port: true changes (fx_gate_next_*, fx_gate_release_*, :93-214). Add fixtures, the same command on both trees, for the cases it lacks, each through `swarm.sh next` and `swarm.sh merge --release`: a fix: true story; a fix-main build (story/fix-main-<sha7>); a story/fix-main-docs decoy; fix: x; a Dependabot pin bump (.github/workflows only); a Renovate bump of go.mod and a nested go.sum; a bot PR that also changes bin/; a user's PR on a dependabot/ branch; gh failing (next's `no patch: non_fix_change cannot tell the fixes` line, merge's refusal). Add fx_gate_release_cached_fresh: `swarm.sh merge --release` for a patch over a story with no fix:, with a `""` (every change a fix) non-fix cache planted for that range. It is refused on both trees, because release_retro reads the gate fresh (`SWARM_GH_FRESH=1 release_changes`, bin/lib/merge.sh:3733) and never takes a cached answer. diff_gate_story_pr gains the PR author for the bot cases. diff_gate_cached (:129) reads NON_FIX_RULE out of the tree's bin/lib/board.sh with sed: plant the cache under a fixed rule 3 instead, with a comment that a rule bump changes it on purpose, so the fixture stops reading source and the port needs no fixture edit. Add a gate_next_fix_true line to tests/speed_list.txt, so patch-gate-switch is timed against the bash.

**Done when:**
- `tests/diff_run.sh --base origin/main HEAD` is clean for every new fixture and for fx_gate_next_cached. On a worktree copy without .git, each of these breaks shows a difference in the run, and the PR quotes the lines: bot_bump taking any author; the fix-main pattern without its `$`; fix: read without cutting its # comment; release_retro calling release_changes without SWARM_GH_FRESH=1 (fx_gate_release_cached_fresh then passes the patch). scripts/select-tests.sh --run passes.
