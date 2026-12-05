---
kind: code
status: blocked
epic: port-reports
port: true
depends_on: [retro-diff-fixtures, port-board-readers, board-store, helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines, helpers-panes]
needs: retro-diff-fixtures: retro_scene (tests/diff_fixtures_retro_lists.sh), a git project with origin/HEAD and a tag, so the retro fixture reuses one scene; the epics this one waits on (port-board-readers, board-store, helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines, helpers-panes): this epic is planned ahead of them, so every story waits until they land
touches: [tests/retro_findings_test.sh:30-day window check, tests/log_finding_test.sh:oosf checks, tests/diff_fixtures_oosf.sh, tests/speed_list.txt:oosf_next line, docs/port/tests.tsv:retro_findings_test.sh row, docs/port/tests.tsv:epic_wait_session_test.sh row, docs/port/tests.tsv:events_tail_lead_test.sh row, docs/port/tests.tsv:flow_run_times_test.sh row, docs/port/tests.tsv:lead_queue_wait_test.sh row, docs/port/tests.tsv:review_test.sh row, docs/port/tests.tsv:gh_calls_test.sh row]
estimate_lines: 200
easy: false
---

# Tests-only: out_of_scope_findings' checks drive swarm.sh from outside, with fixtures for its two callers, and docs/port/tests.tsv's stray port-reports rows name their owners

Needs retro_scene from retro-diff-fixtures. Tests only. Planned ahead of its dependency epics (2026-12-04): it waits until foundation-exit, board-store, helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines, helpers-panes and port-board-readers land.
Two checks source bin/lib/reports.sh and call out_of_scope_findings with no day. Both break once retro-port deletes the function:
- tests/retro_findings_test.sh:76-79, the 30-day window;
- tests/log_finding_test.sh:102-114 (oosf), a 9-field row read as its 8-field twin.
Rewrite each to run `swarm.sh next` over a project whose board has no buildable story, so next's step is one that prints its `idle:` block (bin/lib/board.sh:1008-1021), with a gh stub as next's other fixtures use. Each reads the `  <reason> finding: <line>` lines and keeps its assertion. Date the rows with the real date (`date -v`/`date -d`): bash's default window reads the real clock and ignores SWARM_DASH_NOW.
New tests/diff_fixtures_oosf.sh:
- fx_oosf_next: next's idle block over findings.tsv rows: a text whose newest row is a decline, one a later fixed row closes, one older than 30 days, one a board story carries, one a story on another branch added since its day, a deferred one, and over 5 open, so the cut to 5 shows;
- fx_oosf_retro: `swarm.sh retro --since <tag> --memory <dir>` over the same rows in retro_scene, its findings section.
tests/speed_list.txt gains oosf_next. docs/port/tests.tsv's retro_findings_test.sh row: run tests/port_tests_list_test.sh and set the row's reach as the rule then reads the file.
Five docs/port/tests.tsv rows name port-reports, but nothing here deletes what they reach. Each row is re-pointed to its owner by the header's rule (tests.tsv:15): the first epic in stage order (board/hld/2026-11-18-swarm-dev-v0-32-go-rewrite.md:570-616, the helper epics before it) whose stories delete the code the test reaches, read from the test itself (the stub's target, or each function it calls once it sources bin/lib). Where no planned story deletes it, the row names bash-retired. The PR lists each row beside that code and the deleting story:
- epic_wait_session_test.sh (:57, python3-stub): its badpy stub fails session_state's python3 (bin/lib/agents.sh:902), which helpers-panes ports (session-sites-binary);
- events_tail_lead_test.sh (:64, lib): it sources all five libs and calls their event readers;
- flow_run_times_test.sh (:74, python3-stub): its noclock stub fails now_ms (agents.sh:1814), which no epic file names;
- lead_queue_wait_test.sh (:86, lib): it sources agents.sh and lifecycle.sh for held_story and others;
- review_test.sh (:138 on main b6ccf7d2, lib and python3-stub): its nouuid stub fails start_agent's id mint (agents.sh:696), port-agent-starts'.
gh_calls_test.sh's row (:78) says lib, but the test drives `swarm.sh flow` from outside and sources no bin/lib: set its reach to what the rule reads, and keep port-reports, as flow-port deletes the command it runs.

**Done when:**
- (1) tests/retro_findings_test.sh and tests/log_finding_test.sh pass on the bash, and neither rewritten check sources bin/lib.
- (2) On a worktree copy without .git, the window check goes red when IDLE_FINDING_DAYS is 45, and the twin check goes red when out_of_scope_findings' awk takes the reason from the last field. The PR quotes the FAIL lines.
- (3) tests/diff_run.sh <main> <this branch> fx_oosf_next fx_oosf_retro is clean. fx_oosf_next's stdout holds 5 finding lines, none for the story-carried or branch-added text. The PR quotes them.
- (4) tests/port_tests_list_test.sh and scripts/select-tests.sh --run pass.
- (5) docs/port/tests.tsv's rows for epic_wait_session_test.sh, events_tail_lead_test.sh, flow_run_times_test.sh, lead_queue_wait_test.sh and review_test.sh each name the epic that deletes what the test reaches, or bash-retired, and the PR lists each beside that code and its story. gh_calls_test.sh's reach is what the rule reads. tests/port_tests_list_test.sh passes.
