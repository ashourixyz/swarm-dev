---
kind: code
status: ready
epic: bash-tests-reports
port: true
depends_on: []
touches: [tests/doc_check_test.sh, tests/command_names_test.sh, tests/llms_test.sh, tests/skill_test.sh, tests/roles_test.sh, tests/intervene_test.sh, tests/port_names_test.sh, tests/concurrency_check_test.sh, tests/doc_check_known.txt, cmd/swarm/docs_text_test.go, cmd/swarm/docs_names_test.go, cmd/swarm/roles_check_test.go, cmd/swarm/reader_protected.go:doc_check_test comment, docs/port/README.md:names test and the _commands readers, docs/port/names.tsv:header, internal/conduct/start.go:roles_test comment, internal/reviewagent/start.go:roles_test comment, internal/touchesrows/text_compare_test.go:concurrency_check_test comment, AGENTS.md:doc_check_test lines]
estimate_lines: 340
---

# What the docs, commands and skill say is checked in Go, and their eight bash tests are gone

**Scope:**

Eight files, 942 lines. All cases go to cmd/swarm, since they compare text with the command table (entries), the settings, the roles and the causes; they read files only and start nothing. New docs_text_test.go (the doc check) and docs_names_test.go (the rest).

tests/doc_check_test.sh (390), nothing covered. Port its Python (:41-190) as functions over a file tree that return the bad lines, run first on a small tree with one of each fault (:235-387), then on the repo:
- each `swarm.sh <command>` in docs/, README.md, AGENTS.md, commands/, skills/ and templates/ is an entry of the table. Break: name `swarm.sh nosuch` in a doc.
- each key in the settings table and each `config <key>` is a file in bin/settings.
- each repo path in a code span or link exists, with the bash's exceptions: the Go tree, go.mod, the own-repo folders (merge.OwnList, now called directly), templates, board-only.sh. Break: rename a path in a doc.
- each #anchor names a real heading: GitHub's slugs, repeats, # in a fence ignored. Break: change a heading.
- no line over 150 words outside a code fence (:194-214). Break: join two long lines.
tests/doc_check_known.txt is empty: delete it with its machinery. A path under tests/ that this check meets in docs must still exist, so later epics' PRs are held by it as today.

tests/command_names_test.sh (68), nothing covered: no bare /swarm, which resolves to /swarm-dev:epic, in commands/, skills/, README.md, docs/method.md, docs/reference*.md, docs/assets, bin/swarm.sh, bin/binary.sh or non-test Go; commands/epic.md, hld.md and plan-hld.md exist; hld, epic, plan-hld and swarm name the humanizer skill; ${CLAUDE_PLUGIN_ROOT}/rules.md is named twice in hld and epic, once in plan-epic and plan-hld. Break: write /swarm in a doc.

tests/llms_test.sh (35), nothing covered but its links, which the doc check takes: llms.txt names each path that exists, swarm.sh init and /swarm-dev:swarm; plugin.json's description has no HLD and its version is x.y.z. Break: drop swarm.sh init.

tests/skill_test.sh (68), nothing covered: each `swarm.sh <sub>` in skills/swarm-dev/SKILL.md is an entry; each backticked /<name> is commands/<name>.md or built in; the description has its three trigger phrases and name: is swarm-dev; the body is under 60 lines, names no docs/ or board/ path and copies no line of 40 characters or more; docs/method.md has at most 150 lines. Break: name a missing command.

tests/roles_test.sh (94). Covered, delete: each policy role is started (TestRolesCheckEveryRoleStarted, cmd/swarm/roles_check_test.go:38); policy's line for each role and an unknown one (TestLineEveryRole, internal/policy/policy_test.go:14; TestLineRefusals :74; TestPolicyEntryRefusals, cmd/swarm/policy_test.go:39); a story's role (TestRoleEntry, role_test.go:21). Left, in roles_check_test.go: the reverse, each role a command file's agent line, a role `x` or a start.Request names is one policy.Roles() lists. Break: start a role policy lacks.

tests/intervene_test.sh (118). Covered, delete: kinds, causes, empty line, the old form, the log line, an unwritable log (TestIntervene, internal/intervene/intervene_test.go:26); flow's counts (TestFlowIncidentsCountsWhatInterveneAccepts, internal/sections/flow_incidents_test.go:18). Left: commands/swarm.md names each kind with its cause form and lists every one of intervene's Causes in backticks. Break: add a cause.

tests/port_names_test.sh (89). Covered, delete: the frozen settings still print (TestDefaultsMatchGolden, internal/config/golden_test.go:157); removed ones warn (TestRemovedKeysWarnAndLoadOn, config_test.go:126); lessons_file is silent (TestLessonsFileIsSkippedSilently :166). Left: each command row of docs/port/names.tsv is still an entry; each hook row is still an event in hooks/hooks.json whose script exists, and bin/gh-shim/gh is executable. No fixed row counts: delete-dead-go-entries takes rows out. Break: rename an entry.

tests/concurrency_check_test.sh (80). Covered as rules, delete: when the idle line is given (TestIdle, internal/touchesrows/idle_test.go:246); clashes and list files (TestOverlapSkipsListFiles, clash_test.go:9; TestOverlapComparesWholeParts :39; TestRowsAsBashRecorded, rows_test.go:57). Left, in docs_names_test.go, both in process on a board of two stories:
- commands/swarm.md quotes the idle line as `_next-form idle-warned` prints it (runFixture, cmd/swarm/frame_test.go:42) for a story that waits on one it shares no touches part with; so the wiring at next.go:807-821 is held too. Break: change a word of the line; hand Idle another stories folder.
- story's rows (storyWire.rows, story.go:260), for two ready stories of two epics that share list files and a code part, give the code part alone. Break: hand Rows another stories folder. Leave the _touches-rows entry: tests/board_state_test.sh runs it.

How. Bash files are deleted only in this PR, with their Go tests in place. Standard library only: go.mod has no testify. Prefer the in-process test named here to one that starts the program. Start each helper's name in a new test file with the file's subject, as other PRs add files to the same package. A stub program is written with writeExecutable (cmd/swarm/main_test.go:59), under ForkLock. A cmd/swarm test that starts the whole program or waits over 1 s goes in a new moved_<subject>_test.go and is named TestMoved<Subject>..., so the merge queue's macOS run skips it; no other test has that prefix (AGENTS.md:553). Breaks are made on a worktree copy with no .git. A bug a move turns up is filed on its own, not fixed here. Leave scripts/test-map.tsv and tests/select_tests_test.sh alone: the selector skips a listed test that is gone (#3173). Line numbers are those of main with #3162 and #3172 in.

Text that names a deleted file: change it outside tests/ to name the Go test, in the lines given. Leave comments in tests/ helpers and fixtures: bash-tools-out and speed-run-out delete those files. The lines: AGENTS.md:80 and :292, cmd/swarm/reader_protected.go:85, docs/port/README.md:25 and :85 (drop its list of tests: the Go check reads the command table itself), line 2 of docs/port/names.tsv, internal/conduct/start.go:294, internal/reviewagent/start.go:263, internal/touchesrows/text_compare_test.go:68.

**Done when:**
- git ls-files tests/doc_check_test.sh tests/command_names_test.sh tests/llms_test.sh tests/skill_test.sh tests/roles_test.sh tests/intervene_test.sh tests/port_names_test.sh tests/concurrency_check_test.sh prints nothing.
- git grep -nE '(^|[^a-z_])(doc_check|command_names|llms|skill|roles|intervene|port_names|concurrency_check)_test\.sh' -- ':!board' ':!docs/port-leftovers' ':!scripts/test-map.tsv' ':!tests' ':!*testdata*' prints nothing.
- go test -count=1 -v -run 'DocsText|DocsNames|RolesCheck' ./cmd/swarm passes and lists each new test.
- The PR body has one row for each moved case and each wiring test (the breaks above, one for each bullet at least): the break in the product code, and the FAIL lines of the bash test and of the Go test under that same break.
- The PR body lists each covered case of each bash file, one row a case, with the Go test that holds it (name and file:line), and each case with nothing left to check, with the grep that shows it.
- The PR body gives each new test's own seconds (go test -v), and the times of the go-checks-shard and go-checks-main jobs on this PR's head beside main's last run. No package's tests pass 5 min in one of them.
- The moved cases' rows include one for each of the doc check's five rules.
