---
kind: code
status: blocked
epic: helpers-reports
port: true
depends_on: [helpers-shared-base, helpers-shared-sections]
needs: Nothing: tests only, against the bash.; helpers-shared-base (the store file methods) and helpers-shared-sections (the runner that sends a ported section through the binary): this epic is planned ahead of them, so every story waits until both land
touches: [tests/diff_fixtures_retro_lists.sh, tests/speed_list.txt:retro_lists line]
estimate_lines: 200
easy: false
---

# Tests-only: differential fixtures for swarm.sh retro that reach every rule of the five retro lists, and one where lists fail

Tests only. New tests/diff_fixtures_retro_lists.sh, so each retro list port has an oracle. It is not retro-go-sections' tests/diff_fixtures_retro.sh, so the two never clash. A helper retro_scene builds a git project with origin/HEAD and a v0.1.0 tag (git's names and dates pinned), and:
- events.tsv: reap lines with and without slug= and role=, one with a bad time; lead-hand and user-caught lines; other incidents with and without cause=; a stalled step-up; a line dated before the tag;
- findings.tsv: out-of-scope and deferred declines still open, one that a later fixed row closes, a kind fixed on 3 PRs under a folded name (docs-stale) with no check, and one whose checks: story a merge deleted;
- a memory folder: a tagged note, one tagged under metadata:, an untagged one, MEMORY.md, a subfolder and a .jsonl.
SWARM_DASH_NOW pins today. Fixtures: fx_retro_lists; fx_retro_lists_empty (no events.tsv, no memory folder, no findings); and fx_retro_lists_fail, where lists raise today: events.tsv is a folder (retro_incidents.py's open raises) and a memory note has mode 000 (retro_memories.py:63 raises; the case is left out under root, and the PR says so). retro_report.py prints `error: <name>: <message>` for each and a traceback on stderr (:27-29), and exits 1. That is the oracle the list ports and the runner switch are judged on. tests/speed_list.txt gains retro_lists.

**Done when:**
- (1) tests/diff_run.sh <main> <this branch> fx_retro_lists fx_retro_lists_empty fx_retro_lists_fail is clean, and no fixture makes a gh call. (2) fx_retro_lists prints all five lists with at least one row each; fx_retro_lists_empty prints each list's missing or none line; fx_retro_lists_fail prints the `error: incidents: ` and `error: memories: ` lines, a traceback for each on stderr, and exit 1. The PR quotes them. (3) On a worktree copy without .git, fx_retro_lists goes red against main when retro_memories.py's tagged() ignores metadata:, and when retro_reaped.py stops counting per target. The PR quotes the diffs. (4) scripts/select-tests.sh --run passes.
