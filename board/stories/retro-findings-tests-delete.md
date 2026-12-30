---
kind: code
status: ready
epic: bash-tests-delete
port: true
depends_on: []
touches: [tests/retro_findings_test.sh, tests/retro_incidents_test.sh, tests/retro_recurring_test.sh, tests/non_fix_cache_test.sh, tests/log_finding_test.sh, tests/fail_lines_test.sh, tests/epic_codex_test.sh, internal/logfinding/logfinding_test.go:TestRecord, internal/faillines/unchecked_test.go:TestUnchecked, internal/brief/story_test.go:the mutation rule, internal/brief/rules_test.go:the comment on TestMutationRulePastesFailLines, internal/brief/review_rules_test.go:the comment on TestReviewRulesFindingNames, internal/layers/instructions_test.go, internal/layers/codexreview_test.go:header comment, docs/reference-logs.md:what covers a FAIL line]
estimate_lines: 160
---

# The bash tests of retro, findings and fail-lines are gone

**Scope:**

- Delete the seven bash tests named below (1,240 lines). The three retro_ files and non_fix_cache_test.sh go as they are. Names and line numbers are of main with #3162 and #3172 in it (3be885115). If a line moved, find the test by its name. Make every break in a copy of the worktree without `.git`.
- **Write:**
- (1) From log_finding_test.sh, rows in TestRecord (internal/logfinding/logfinding_test.go:71): `--round` refuses an empty value, x, -1 and 1.5. Break: roundForm (internal/logfinding/logfinding.go:38) becomes `^.{0,3}$`.
- (2) From fail_lines_test.sh, a case in TestUnchecked (internal/faillines/unchecked_test.go:205): the diff removes a check from a heredoc fixture and adds the same check as a live one, and the new one is still named. Break: heredocs are tracked on the `+` side only.
- (3) From fail_lines_test.sh, beside TestStoryBriefCleanup (internal/brief/story_test.go:81): a story's brief holds the mutation rule's whole text. Break: drop s.MutationRule() from internal/brief/story.go:80.
- (4) From fail_lines_test.sh and epic_codex_test.sh, one table over the repo's text files in a new internal/layers/instructions_test.go: AGENTS.md's paragraph that starts `- Prove a mutation` says before the PR opens, after it opens, on a copy without `.git`, and push what is ready; no file in commands/, bin/ or hooks/ holds `codex exec review`; each `log-finding` line of docs/method.md and docs/reference*.md has `--reviewer`; each `--declined` in the outer-loop section of docs/reference*.md is followed by a reason. The test fails when a file or section it reads is missing. Break: edit one word in each text, in the copy.
- **Go has it.** One row for each rule, with the Go test that holds it:
- retro_findings_test.sh: which declined findings are open since the tag: TestOpenAsBashRecorded (internal/findingsopen/open_test.go:227). next's 30 days: TestOpenDefaultDayIsTheRealClocks (internal/findingsopen/open_test.go:401).
- retro_findings_test.sh: the section's lines and its empty line: TestRetroNotesAsRecorded (internal/sections/retro_notes_test.go:119).
- retro_findings_test.sh: the tag's local day: TestReads (internal/retro/reads_test.go:366), TestRetroRun (internal/retro/retro_test.go:105).
- retro_findings_test.sh: the temp file and a failed section: TestRetroRunTempFile (internal/retro/retro_test.go:171), TestRetroCmdRunsTheSections (cmd/swarm/retro_test.go:47). An unreadable log: TestRetroEventsFailures (internal/sections/retro_events_test.go:125).
- retro_incidents_test.sh: which incidents the window holds: TestRetroEventsAgainstPython (internal/sections/retro_events_test.go:74), TestFlowIncidentsCountsWhatInterveneAccepts (internal/sections/flow_incidents_test.go:18), TestReads, TestReadsWindowDayNoTime (internal/retro/reads_test.go:491).
- retro_recurring_test.sh: the window's kinds: TestRetroRecurringListsTheWindowsKinds (internal/sections/retro_recurring_test.go:108). A checks: story on origin or only local: TestBoardGit (internal/recurring/git_test.go:91).
- non_fix_cache_test.sh: the file's name, each answer read and written: TestNonFixKeyNamesTheFileThePythonNamed (internal/ghcache/nonfix_test.go:37), TestGetNonFixReadsWhatThePythonRead (internal/ghcache/nonfix_test.go:65), TestPutNonFixWritesWhatThePythonWrote (internal/ghcache/nonfix_test.go:116). next's use of it: TestReleaseReadsNonFix (cmd/swarm/release_reads_test.go:227). No product code calls the `_non-fix-cache` entry: it stays, untested, and a later story deletes it.
- log_finding_test.sh: rows, cuts and refusals, with (1): TestRecord. Flags: TestParseFlags (internal/logfinding/logfinding_test.go:27), TestStaleParseFlags (internal/logfinding/logfinding_test.go:47). The entry: TestLogFinding (cmd/swarm/logfinding_test.go:22).
- log_finding_test.sh: the stale event: TestStart (internal/cmdevent/cmdevent_test.go:109). The reviewers: TestFields (internal/framefields/fields_test.go:61). A 9-field row: TestMovedChecksNinthField (internal/report/moved_checks_test.go:72).
- fail_lines_test.sh: which new tests are named, with (2): TestUnchecked. What covers them: TestCovered (internal/faillines/match_test.go:53), TestNamesNamed (internal/faillines/names_test.go:141).
- fail_lines_test.sh: a stacked parent's tests: TestFindingsStackedParents (internal/findings/findings_test.go:240), TestFailLinesStackedParent (cmd/swarm/fail_lines_test.go:136). A refused diff: TestFindingsDiffRefused (internal/findings/findings_test.go:181).
- fail_lines_test.sh: the rule's text, with (3) and (4): TestRules (internal/brief/rules_test.go:67), TestMutationRulePastesFailLines (internal/brief/rules_test.go:144).
- epic_codex_test.sh: the finding rule in a review brief (each reason, escaped, deferred proved real, one reviewer mapping): TestReviewTail (internal/brief/review_tail_test.go:42)'s goldens.
- epic_codex_test.sh: no Go file runs codex exec review, with (4): TestRealTreeCodexReview (internal/layers/codexreview_test.go:294).
- **Also:** docs/reference-logs.md:1193 gives `FAIL tests/fail_lines_test.sh 3s` as an example: use `tests/x_test.sh`. Fix the comments in internal/brief/rules_test.go:141, internal/brief/review_rules_test.go:61 and internal/layers/codexreview_test.go:16. Leave internal/report/findings_compare_test.go:48 and moved_checks_test.go, and tests/diff_fixtures_findings.sh:7: other open plans edit or delete those files.

**Done when:**
- `git ls-files tests/retro_findings_test.sh tests/retro_incidents_test.sh tests/retro_recurring_test.sh tests/non_fix_cache_test.sh tests/log_finding_test.sh tests/fail_lines_test.sh tests/epic_codex_test.sh` prints nothing, and `git grep -nE '(^|[^a-z_])(retro_findings|retro_incidents|retro_recurring|non_fix_cache|log_finding|fail_lines|epic_codex)_test\.sh' -- . ':!board' ':!docs/port-leftovers' ':!scripts/test-map.tsv' ':!tests/dropped_holds_cases'` prints only lines in the files the scope says to leave (internal/report/findings_compare_test.go, internal/report/moved_checks_test.go, tests/diff_fixtures_findings.sh) or in a bash test another story of this epic deletes.
- The PR has a table for each deleted file with one row for each rule or case it checks: the Go test and case that holds it, or the reason its subject is gone. Checks that one Go case holds share a row (a row for each `ok` line would pass GitHub's 65,536 characters). A check in no row, or one no named test holds, fails this: write it in Go, or keep the file and say so.
- Each case under **Write** has, for each break the scope gives it, two FAIL lines in the PR: the bash file's, run in the copy before the file goes, and the new Go test's. Where the scope says the bash never checked it, the Go FAIL line alone.
- Each row under **Go has it** has one break of its rule in the PR and the FAIL line it gives in a test the row names. Where the bash ran a swarm.sh command and the row's tests are all outside cmd/swarm, it also has the FAIL line of a cmd/swarm test once the command's call of that rule is cut (rows behind one call share that break; an entry the scope says nothing calls needs none). A break the bash catches and no Go test does is a case to write here. If such cases take the new Go past 300 lines, stop and tell the lead, who splits the story.
- `gofmt -l .` prints nothing, and go vet, errcheck, `make check`, go test over each changed package and `scripts/select-tests.sh --run` pass. No product code changes.
- The PR body gives each new test's own seconds (`go test -v`), and the times of the go-checks-shard and go-checks-main jobs on this PR's head beside main's last run. No package's tests pass 5 min in one of them. If the new tests would take one past it, stop and say so: the lead adds a shard to .github/workflows/go.yml.
