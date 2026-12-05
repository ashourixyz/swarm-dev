---
kind: code
status: blocked
epic: port-reports
port: true
depends_on: [outcomes-diff-fixtures, port-board-readers, board-store, helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines, helpers-panes]
needs: outcomes-diff-fixtures: outcomes_scene and its FX_GH, so the cache fixtures reuse one scene; the epics this one waits on (port-board-readers, board-store, helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines, helpers-panes): this epic is planned ahead of them, so every story waits until they land
touches: [tests/diff_fixtures_outcomes_cmd.sh]
estimate_lines: 210
easy: false
---

# Tests-only: differential fixtures for outcomes' own rules: its stops, the story fields and the outcomes-prs.tsv cache

Needs outcomes_scene from outcomes-diff-fixtures. Tests only. Planned ahead of its dependency epics (2026-12-04): it waits until foundation-exit, board-store, helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines, helpers-panes and port-board-readers land.
fx_outcomes and its siblings run one pass over a fresh project, so the cache rules (bin/lib/reports.sh:196-229) and the stops have no oracle. New tests/diff_fixtures_outcomes_cmd.sh over outcomes_scene:
- fx_outcomes_cache: .swarm/outcomes-prs.tsv seeded with a line in today's format for one finished story, so no gh pr list runs for it; then two runs in one fixture, the second making no call for the finished stories the first cached; then a rebuild that day changes the key and reads gh again;
- fx_outcomes_cache_open: a finished story whose PR is open, and one with a pending check: neither is cached;
- fx_outcomes_cache_bad: outcomes-prs.tsv is a folder, so the warning line prints and the exit is 0;
- fx_outcomes_cache_off: SWARM_GH_CACHE set empty: no cache file;
- fx_outcomes_usage: a bad --since, --since with no value, a stray argument, and no agents.tsv: each exit 1;
- fx_outcomes_kinds: a kind: lead story with escalated_from: code (default), a story whose kind: sits only in its state file, a story with no repo, and one gone from the board and its history;
- fx_outcomes_empty_text: found stories whose text is empty once $(...) cuts its trailing newlines: a zero-byte and a newline-only file on the board, and a story a merge deleted whose last version was each. bash tests the text, not the file (bin/lib/reports.sh:192,199,202,210), so kind takes no code default, finished stays empty and asked stays empty for each.
FX_CALLS names each gh call.

**Done when:**
- (1) tests/diff_run.sh <main> <this branch> on the seven fixtures is clean, and fx_outcomes_cache's calls show no gh pr list for the cached stories. The PR quotes them, and fx_outcomes_empty_text's four meta-driven rows.
- (2) On a worktree copy without .git, fx_outcomes_cache goes red against main when the cache key drops the build count, fx_outcomes_kinds when escalated_from keeps ` (default)`, and fx_outcomes_empty_text when the kind default tests the file's presence, not the text. The PR quotes the diffs.
- (3) scripts/select-tests.sh --run passes.
