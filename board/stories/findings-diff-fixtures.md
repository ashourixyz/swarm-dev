---
kind: code
status: blocked
epic: port-reports
port: true
depends_on: [nopy-expect, port-board-readers, board-store, helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines, helpers-panes]
needs: nopy-expect: FX_EXPECT, which the later body fixture sets; the epics this one waits on (port-board-readers, board-store, helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines, helpers-panes): this epic is planned ahead of them, so every story waits until they land
touches: [tests/diff_fixtures_findings.sh, tests/speed_list.txt:findings line]
estimate_lines: 210
easy: false
---

# Tests-only: differential fixtures for swarm.sh findings that reach every rule of findings and fail_lines

Needs FX_EXPECT from nopy-expect. Tests only. Planned ahead of its dependency epics (2026-12-04): it waits until foundation-exit, board-store, helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines, helpers-panes and port-board-readers land.
No differential fixture runs `swarm.sh findings`; tests/fail_lines_test.sh drives it from outside but is no oracle for a port. New tests/diff_fixtures_findings.sh, with an FX_GH stub for gh repo view, api pulls/<n>, the head's check-runs, each run's annotations, code-scanning alerts, pr view and pr diff, all named in FX_CALLS:
- fx_findings: annotations on two runs and none on a third, a null start_line and a multi-line message, two open alerts, a PR body with FAIL lines, and a diff that adds a Go TestX and a TestMain, a Python async def test_x, a check line in an existing tests/*_test.sh, a new tests/*_test.sh named by its bare file name in a FAIL line, a JS it() whose backquoted name holds an escaped quote, a check name with a $var expansion, a heredoc holding a check line, a test a removed line also names, a non-ASCII letter in a test name and a no-break space before check (Python's \w and \s are Unicode);
- fx_findings_no_scan: code scanning fails, so the not-available line prints;
- fx_findings_diff_refused: pr diff exits 1, so the not-checked line prints and the exit is 0;
- fx_findings_bad: an unknown repo, a PR that is not a number, no GitHub origin, pulls/<n> failing, and a missing <pr>: each exit and die as today.
tests/speed_list.txt gains findings.

**Done when:**
- (1) tests/diff_run.sh <main> <this branch> fx_findings fx_findings_no_scan fx_findings_diff_refused fx_findings_bad is clean, and each fixture names its gh calls in FX_CALLS.
- (2) fx_findings' stdout holds a rules-unchecked line for each new test with no FAIL line and none for a covered one, a `None` start line and both alert lines. The PR quotes them.
- (3) On a worktree copy without .git, fx_findings goes red against main when fail_lines' TestMain lookahead is dropped, and when name_pat's leading (?<!\w) is dropped. The PR quotes the diffs.
- (4) scripts/select-tests.sh --run passes.
