---
kind: code
status: blocked
epic: port-status
port: true
depends_on: [foundation-exit, port-lead-queue-agents]
needs: the epics this one waits on (foundation-exit, port-lead-queue-agents): this epic is planned ahead of them, so every story waits until they land
touches: [tests/diff_fixtures_swarms.sh, tests/speed_list.txt:swarms line, scripts/test-map.tsv:tests/diff_fixtures_swarms.sh row]
estimate_lines: 220
easy: true
---

# Differential fixtures and a speed row for swarm.sh swarms

Needs no story. Tests only: new tests/diff_fixtures_swarms.sh with an sh herdr stub (no python3) that answers the workspace, pane and agent lists from files. Cases: no lead workspace; one lead whose workspaces are owned by dir, by a board kept outside the repo (board_dir with ~), and by the lead-agents record; a label part that is the dir's name and its path_hash; another project's workspace whose dir shares the name (left out); an older label with no ` · `; a pane in a worktree of a repo with no swarm config (skipped); an agent with no name; a list that is not JSON; no list; a list cut at SWARM_REPORT_SECONDS=1. tests/speed_list.txt gains `swarms` (fx_swarms, the owned-by-dir case). Its scripts/test-map.tsv row.

**Done when:**
- (1) tests/diff_run.sh --base origin/main is clean on the new fixtures, both trees bash. (2) On a worktree copy without .git with fits() matching a label part by prefix, tests/diff_run.sh against the unbroken tree reports the shared-name fixture's difference. The PR quotes it. (3) CI's speed job passes on the PR with the swarms row. (4) scripts/select-tests.sh --run passes.
