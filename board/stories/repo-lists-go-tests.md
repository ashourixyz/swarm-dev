---
kind: code
status: ready
epic: bash-tests-reports
port: true
depends_on: []
touches: [tests/port_locks_test.sh, tests/port_swarm_names_test.sh, tests/port_fields_test.sh, tests/removed_test.sh, tests/events_fixture_test.sh, tests/workflow_triggers_test.sh, tests/fixtures/events/redact.py, docs/port/fields.tsv, internal/layers/locks_test.go, internal/layers/swarm_names_test.go, internal/layers/removed_names_test.go, internal/layers/workflow_triggers_test.go, internal/events/golden_test.go, docs/port/README.md:swarm-names locks and fields items, docs/port/locks.tsv:header, docs/port/swarm-names.tsv:header, internal/merge/lock.go:port_locks_test comment, internal/unblock/unblock.go:port_fields_test comment, internal/codexreview/prompt_test.go:port_swarm_names_test comment, internal/config/config_test.go:removed_test comment, AGENTS.md:removed_test and workflow_triggers_test lines, .github/workflows/macos.yml:workflow_triggers_test comment]
estimate_lines: 335
---

# The lock, SWARM_ name, removed name and workflow lists are checked in Go, and their six bash tests are gone

**Scope:**

Six files, 1,106 lines. Cases go to internal/layers, one to internal/events. internal/layers walks the module already (walk_test.go: moduleRoot, fileRecord): reuse it, and follow its pattern of a fixture tree that proves the check finds each form, then the real tree.

tests/port_locks_test.sh (398), nothing covered. New locks_test.go:
- each place non-test Go under cmd/ and internal/ takes a lock has a row in docs/port/locks.tsv, and no function takes one more often than its row's n (the bash :276-395). A scan of the syntax tree finds the forms the awk's Go half looks for (:33-274): os.Mkdir and os.Link as a lock, O_EXCL, flock, and calls of the lock helpers. The bash and Python forms go: all 61 sites found on 2026-12-30 are in Go, none in bin/ or hooks/. Before you delete the bash, show both list the same sites. Break: delete one row; add a second take to one function.
- on a fixture tree the scan finds each form and none of the look-alikes, mu.Lock() among them (:288-367). Break: drop one form.
- each row has seven fields, n is a whole number, no file, function and expression repeat, and the header's count matches (:369-380). Break: repeat a row.

tests/port_swarm_names_test.sh (79), nothing covered. New swarm_names_test.go: each SWARM_[A-Z0-9_]+ in a non-test file under bin/, hooks/, cmd/ or internal/ has one row in docs/port/swarm-names.tsv; a row no file names, a row whose files differ, a repeated row and a kind other than setting, handoff, seam or internal fail; the scan finds SWARM_PROJECT. Break: delete a row; add a name to a file.

tests/port_fields_test.sh (209), gone with its list, no new Go: it checks docs/port/fields.tsv's own rows, and nothing else reads that file (git grep fields.tsv finds docs/port/README.md, a comment in internal/unblock/unblock.go and the test). Delete docs/port/fields.tsv too. In docs/port/README.md take out its item (:28-32) and its name at :38, and say 'A name or lock' at :45. In internal/unblock/unblock.go drop the comment at :25-26.

tests/removed_test.sh (117). Covered, delete: a removed key warns and loads on (TestRemovedKeysWarnAndLoadOn, internal/config/config_test.go:126; TestRemovedKeysMatchGolden, golden_test.go:233); an unknown key stops (TestUnknownKeyListsKeysInOrder, config_test.go:106); cost, features, review-yield and lessons point to their new home (TestEntriesMovedPrintTheirPointer, cmd/swarm/moved_test.go:7; TestLessonsMovedPointsOrRefuses :29). Left, new removed_names_test.go, one table of pattern, folders and allowed lines (:25-91): removed keys nowhere in bin/ or non-test Go but their own list; DOCS_GONE nowhere in docs/, commands/, templates/ or skills/ but names.tsv's removed-setting rows; LESSONS_GONE nowhere in bin/, commands/ or rules.md; `verify` in bin/*.sh only as --verify and gh attestation verify (the LEGACY_BUILDER_ROLES form is gone); commands/swarm.md's collect step and AGENTS.md's log-finding item keep their words, and neither files a checks: story. Break: put one removed word in each folder. Do not check tests/: bash-tools-out deletes it.

tests/events_fixture_test.sh (158). Covered, delete: the fixture's rows have 5 fields (goldenSample, internal/events/golden_test.go:130). Gone: redact.py made the fixture once; delete tests/fixtures/events/redact.py too, as only this test names it. Keep tests/fixtures/events/v0.29.1-sample.tsv, which 8 Go packages read. Left, in golden_test.go: every row's time is ISO Z, at most 400 rows, exactly 37 outcomes hold '=', and no /Users path, herdr pane id or URL outside github.com/o/r is in it. Break: put a /Users path in a copy.

tests/workflow_triggers_test.sh (145), nothing covered. New internal/layers/workflow_triggers_test.go (ci-scripts-to-go adds its own workflow_jobs_test.go there: share no file and no helper name), by line, as the standard library has no YAML: no workflow lists ready_for_review; each pull_request workflow has the concurrency block; no job has if: always(); every go test over ./... has -timeout; a test in a moved_*_test.go file starts with TestMoved and no other does (:98-142). Its cases of the bash reader itself (:51-89, :120-123, :134-139) go. Break: one per rule, on a copy of a workflow.

How. Bash files are deleted only in this PR, with their Go tests in place. Standard library only: go.mod has no testify. Prefer the in-process test named here to one that starts the program. Start each helper's name in a new test file with the file's subject, as other PRs add files to the same package. A stub program is written with writeExecutable (cmd/swarm/main_test.go:59), under ForkLock. A cmd/swarm test that starts the whole program or waits over 1 s goes in a new moved_<subject>_test.go and is named TestMoved<Subject>..., so the merge queue's macOS run skips it; no other test has that prefix (AGENTS.md:553). Breaks are made on a worktree copy with no .git. A bug a move turns up is filed on its own, not fixed here. Leave scripts/test-map.tsv and tests/select_tests_test.sh alone: the selector skips a listed test that is gone (#3173). Line numbers are those of main with #3162 and #3172 in.

Text that names a deleted file: change it outside tests/ to name the Go test, in the lines given. Leave comments in tests/ helpers and fixtures: bash-tools-out and speed-run-out delete those files. The lines: AGENTS.md:108, :553, :557 and :560, docs/port/README.md:15 and :20, line 2 of docs/port/locks.tsv, line 3 of swarm-names.tsv, internal/merge/lock.go:9, internal/codexreview/prompt_test.go:20, internal/config/config_test.go:124, .github/workflows/macos.yml:100.

**Done when:**
- git ls-files tests/port_locks_test.sh tests/port_swarm_names_test.sh tests/port_fields_test.sh tests/removed_test.sh tests/events_fixture_test.sh tests/workflow_triggers_test.sh prints nothing.
- git grep -nE '(^|[^a-z_])(port_locks|port_swarm_names|port_fields|removed|events_fixture|workflow_triggers)_test\.sh' -- ':!board' ':!docs/port-leftovers' ':!scripts/test-map.tsv' ':!tests' ':!*testdata*' prints nothing.
- go test -count=1 -v -run 'Lock|SwarmNames|RemovedNames|WorkflowTriggers|Golden|Sample' ./internal/layers ./internal/events passes and lists each new test.
- The PR body has one row for each moved case and each wiring test (the breaks above, one for each bullet at least): the break in the product code, and the FAIL lines of the bash test and of the Go test under that same break.
- The PR body lists each covered case of each bash file, one row a case, with the Go test that holds it (name and file:line), and each case with nothing left to check, with the grep that shows it.
- The PR body gives each new test's own seconds (go test -v), and the times of the go-checks-shard and go-checks-main jobs on this PR's head beside main's last run. No package's tests pass 5 min in one of them.
- git ls-files docs/port/fields.tsv prints nothing, and git grep -n fields.tsv prints only lines under board/, docs/port-leftovers and tests/dropped_holds_cases.
- For port_locks and port_swarm_names, the PR body shows the bash scan and the Go scan name the same sites and names on the same commit.
