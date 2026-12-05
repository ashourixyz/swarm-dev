---
kind: code
status: blocked
epic: port-reports
port: true
depends_on: [outcomes-diff-fixtures, dataset-switch, port-board-readers, board-store, helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines, helpers-panes]
needs: outcomes-diff-fixtures: outcomes_scene; dataset-switch: fx_dataset's repo that holds each story's merge, reused for the skip cases; the epics this one waits on (port-board-readers, board-store, helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines, helpers-panes): this epic is planned ahead of them, so every story waits until they land
touches: [tests/diff_fixtures_dataset_cmd.sh]
estimate_lines: 170
easy: false
---

# Tests-only: differential fixtures for dataset's own rules: its stops, gh down and the skipped stories

Needs outcomes_scene from outcomes-diff-fixtures and fx_dataset's merge repo from dataset-switch. Tests only. Planned ahead of its dependency epics (2026-12-04): it waits until foundation-exit, board-store, helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines, helpers-panes and port-board-readers land.
fx_dataset and fx_dataset_kept cover the writer. dataset_report's own rules (bin/lib/reports.sh:256-296) have no oracle. New tests/diff_fixtures_dataset_cmd.sh:
- fx_dataset_args: an extra argument, and no agents.tsv: each exit 1;
- fx_dataset_gh_down: gh pr list and gh auth status both fail, so dataset dies and .swarm/dataset.jsonl is left as it was;
- fx_dataset_skips: a story with no repo, one gone from the board and its history, and one whose repo gh cannot read while gh auth status passes: the skipped line on stderr, and their last lines kept;
- fx_dataset_outcomes_fail: outcomes fails (agents.tsv unreadable), so dataset dies and the file is left as it was;
- fx_dataset_empty_text: merged stories whose text is empty once $(...) cuts its trailing newlines (a zero-byte file on the board, and a deleted story whose last version was newline-only): each is skipped and counted, as bash's `[[ -z "${text}" ]]` does (bin/lib/reports.sh:272), and its last line kept.
FX_CALLS names each gh call, gh auth status among them.

**Done when:**
- (1) tests/diff_run.sh <main> <this branch> on the five fixtures is clean, fx_dataset_gh_down's files show dataset.jsonl unchanged, and fx_dataset_empty_text's stderr counts both empty stories. The PR quotes them.
- (2) On a worktree copy without .git, fx_dataset_skips goes red against main when the skipped count is not printed, fx_dataset_gh_down when gh auth status is not asked, and fx_dataset_empty_text when the skip tests the file's presence, not the text. The PR quotes the diffs.
- (3) scripts/select-tests.sh --run passes.
