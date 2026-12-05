---
kind: code
status: blocked
epic: helpers-reports
port: true
depends_on: [oj-go-phases, oj-go-waits, oj-go-rework, recurring-go-rules, recurring-go-git, outcomes-diff-fixtures, nopy-expect, go-report-findings, helpers-shared-base, helpers-shared-sections]
needs: oj-go-phases: Parsed, PROf, Minutes, TimeInState and GreenAt. oj-go-waits: the review times, the status parse, Held, ReadyWait and GreenToReview. oj-go-rework: the rework column. recurring-go-rules: Block and DatedFixes. recurring-go-git: BoardLog and CheckStory. outcomes-diff-fixtures: outcomes_scene, for the body fixtures. nopy-expect: FX_EXPECT. go-report-findings (https://github.com/redscaresu/swarm-dev/pull/1228): report.FindingRows.; helpers-shared-base (the store file methods) and helpers-shared-sections (the runner that sends a ported section through the binary): this epic is planned ahead of them, so every story waits until both land
touches: [internal/outcomesjoin/join.go, internal/outcomesjoin/join_test.go, cmd/swarm/outcomesjoin.go, cmd/swarm/outcomesjoin_test.go, bin/ported/_outcomes-join, bin/swarm.sh:READ_ONLY_COMMANDS line and its comment, tests/events_test.sh:RO_EXPECTED line, docs/port/swarm-names.tsv:SWARM_META row, docs/port/swarm-names.tsv:SWARM_REWORK_SINCE row, docs/port/swarm-names.tsv:SWARM_BACKLOG_CONDUCTOR row, docs/port/swarm-names.tsv:SWARM_ROWS row, docs/port/swarm-names.tsv:SWARM_GH_CACHE row, docs/port/swarm-names.tsv:SWARM_GH_FRESH row, docs/port/swarm-names.tsv:SWARM_FINDING_REVIEWERS row, tests/diff_fixtures_outcomes_join.sh, tests/nopy_list.txt:fx_outcomes_join_body line]
estimate_lines: 290
easy: false
---

# The binary's _outcomes-join entry: outcomes_join.py's join and recurring block in Go, which bash does not run yet

Needs those. Go that bash does not run yet (P10; oj-switch switches the call). internal/outcomesjoin gains the join, rule for rule:
- meta from SWARM_META (:6): lines of six fields;
- the rows from SWARM_ROWS, with the width check and its stderr line (:118-133);
- each finding to the latest build on its PR that started on or before it (:134-140);
- the header and each row (:274-303): columns are only ever appended;
- after a blank line, recurring's block over RECURRING_DAYS 30 and RECURRING_MIN_PRS 3 (:305-310).
A Go table pins those rules case by case, each want as outcomes_join.py gave it, so the test starts no python3; the PR shows the Python run.
Entry _outcomes-join <findings> <board> <events> in cmd/swarm/outcomesjoin.go. It reads SWARM_META, SWARM_ROWS, SWARM_REWORK_SINCE, SWARM_BACKLOG_CONDUCTOR, and SWARM_GH_CACHE and SWARM_GH_FRESH as outcomes_report hands them (bin/lib/reports.sh:236-238). SWARM_FINDING_REVIEWERS reaches report's finding readers as report.py reads it (report.py:59). Today comes through clock. Marker bin/ported/_outcomes-join. It writes nothing but the gh cache, as outcomes does. It joins READ_ONLY_COMMANDS (bin/swarm.sh:884) and RO_EXPECTED (tests/events_test.sh:181), one line each, with a line in the comment above READ_ONLY_COMMANDS, so its body fixture logs no events.tsv line, as outcomes logs none. In docs/port/swarm-names.tsv each of these rows lists exactly the files that name it, its new Go files among them: SWARM_META, SWARM_ROWS, SWARM_REWORK_SINCE, SWARM_BACKLOG_CONDUCTOR, SWARM_GH_CACHE, SWARM_GH_FRESH and SWARM_FINDING_REVIEWERS.
Body fixture fx_outcomes_join_body in tests/diff_fixtures_outcomes_join.sh runs the same body on both trees, each from its own temp project built with outcomes_scene: on a tree with bin/ported/_outcomes-join it runs `swarm.sh _outcomes-join <findings> <board> <events>`, and on one without it runs the helper the entry replaces, `python3 bin/lib/outcomes_join.py <findings> <board> <events>`, with the same environment. So stdout, stderr, exit, files (events.tsv and the gh cache among them) and gh calls are all compared, and nothing is dropped. It sets FX_EXPECT to the join's header line (nopy-expect), and tests/nopy_list.txt gains its line, with python3. Its SWARM_ROWS is the bash's own outcomes_rows output over the scene, which the fixture's build writes. FX_GH answers rework's merged search, and FX_CALLS names it. fx_outcomes_join_body_gh_down is the same with every gh call failing.

**Done when:**
- (1) The Go table test passes, each want as the Python gave it. (2) tests/diff_run.sh --base <base> <head> is clean on fx_outcomes_join_body and fx_outcomes_join_body_gh_down, and tests/nopy_test.sh passes with its line. On a worktree copy without .git, nopy_test.sh goes red with bin/ported/_outcomes-join deleted (the fixture then runs python3), with the entry returning before its body (FX_EXPECT unmet), and with the entry starting `python3 -c 1`. The PR quotes the FAIL lines. (3) On a worktree copy without .git, the table test and the body fixture go red when the width check is dropped, when a finding goes to the earliest build on its PR, and when the recurring block loses its blank line. The PR quotes the FAIL lines. (4) tests/events_test.sh, tests/port_swarm_names_test.sh, go test ./... and scripts/select-tests.sh --run pass.
