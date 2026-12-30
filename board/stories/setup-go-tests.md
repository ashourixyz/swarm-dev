---
kind: code
status: ready
epic: bash-tests-reports
port: true
depends_on: []
touches: [tests/init_test.sh, tests/init_bounds_test.sh, tests/doctor_test.sh, internal/initproject/templates_test.go, internal/initproject/written_test.go, internal/initproject/board.go:init_test comment, internal/doctor/doctor_test.go, cmd/swarm/init_test.go, cmd/swarm/moved_init_bounds_test.go, cmd/swarm/doctor_test.go:TestDoctorArguments, cmd/swarm/doctor_machine_test.go]
estimate_lines: 275
---

# Init and doctor are tested in Go, and their three bash tests are gone

**Scope:**

Three files, 785 lines. Cases go to internal/initproject and internal/doctor, a few to cmd/swarm.

tests/init_test.sh (475). Covered, delete: board files copied, changed or missing, a second run, CRLF .gitignore, board_dir, the settings steps, Board.base replaced or kept (TestBoardAsTheBashRecorded, internal/initproject/board_test.go:102; TestBoardReplaceFailing :433); the CI file, hook, hooksPath, origin and Commit line (TestRepo, repo_test.go:351; TestRepoHookPerm :373); bounds on asking origin (TestInitAskBound, cmd/swarm/init_test.go:127; TestInitLocalBound :112; TestRunGroupKillsAtBound, internal/adapter/git/git_test.go:126); the merge rule's steps (TestAllowedAsTheBashRecorded, internal/allowrule/allowrule_test.go:79); --auto-mode-done and usage (TestClaudeAutoModeDoneWritesToday, claude_test.go:20; TestInitArguments, init_test.go:75); refusals (TestInitCheck :92); the settings path with no CLAUDE_CONFIG_DIR, and an executable hook (TestInitSetsTheProjectUp :57). Left, in new internal/initproject/templates_test.go and written_test.go:
- init copies each file of the real templates/docs byte for byte (the tests above use a frozen copy); the HLD template has grants: [] and its ten sections, Board.base its hld and Retros views. Break: drop one file from the copy list.
- each past templates/docs/Board.base in git history is in boardBasePast (board.go:32). go.yml checks out the full history (fetch-depth: 0, :55 and :184); in a shallow clone the test skips and says so. Break: remove one hash.
- the written .github/swarm-board-only.sh gives board_only true or false for the bash's 7 path sets (:215-228). Break: let a code path pass.
- the written ci.yml's make check step: no target prints ::error:: and exits 1, else it runs it. The written pre-commit hook: board-only skips, a failing check refuses, no target warns, retros/v1.0.0.md against retros/x.sh. These two run bash, as a user's project does. Break: exit 0 with no target.
- a Board.base hard-linked to a past template: the new file replaces it, the other link keeps its bytes, .tmp is untouched, the mode under umask 002. Break: write in place.
In cmd/swarm/init_test.go: with the rule and autoMode both set init prints neither step, and init logs its event line. Break: always print the step.

tests/init_bounds_test.sh (110). Covered, delete: the hung group is killed at the bound (TestHasMakeTargetKillsMakesWholeGroupAtTheBound, internal/adapter/store/store_test.go:1099; TestRunGroupKillsAtBound, git_test.go:126). Left, new cmd/swarm/moved_init_bounds_test.go with SWARM_INIT_WAIT=1 and a stub that sleeps: a hung make -n prints the no-check-target line; a hung git rev-parse --show-toplevel says 'not in a git repo'; a hung git config core.hooksPath writes no hook and says 'wrote no hook: cannot read core.hooksPath (git config exited 142)'; each ends inside the bound. Break: pass no bound to that read.

tests/doctor_test.sh (200). Covered, delete: the go cache line, origin, the install line per platform, codex, the exit code, the merge rule (internal/doctor/doctor_test.go: TestGoCacheLine :138, TestOrigin :95, TestInstallLineFollowsPlatform :66, TestCodexLine :115, TestExit :83, TestMergeAllowed :34; TestDoctorCodexProvider, cmd/swarm/doctor_test.go:54). Gone: 'no python3 on PATH', as nothing in bin/ or hooks/ may call it. Left:
- Checks(Found) (internal/doctor/doctor.go:127) is pure: a Found with everything gives the 14 ok lines in order; each of 12 pieces missing gives its missing: line and Fix:; codex = off and merge = human print 'not needed'. One table in doctor_test.go. Break: swap two install lines.
- the entry fills Found from the machine: HERDR_ENV, herdr --version, gh auth, trust, origin, brew or apt-get, sha256sum or shasum, GOCACHE; exit 1 or 0; it writes nothing (runFixture's writes). Two runs in new cmd/swarm/doctor_machine_test.go over a PATH of stubs. Break: read shasum only.
- doctor --fix prints doctorUsage: add stderr to TestDoctorArguments (:44). Break: change the text.

How. Bash files are deleted only in this PR, with their Go tests in place. Standard library only: go.mod has no testify. Prefer the in-process test named here to one that starts the program. Start each helper's name in a new test file with the file's subject, as other PRs add files to the same package. A stub program is written with writeExecutable (cmd/swarm/main_test.go:59), under ForkLock. A cmd/swarm test that starts the whole program or waits over 1 s goes in a new moved_<subject>_test.go and is named TestMoved<Subject>..., so the merge queue's macOS run skips it; no other test has that prefix (AGENTS.md:553). Breaks are made on a worktree copy with no .git. A bug a move turns up is filed on its own, not fixed here. Leave scripts/test-map.tsv and tests/select_tests_test.sh alone: the selector skips a listed test that is gone (#3173). Line numbers are those of main with #3162 and #3172 in.

Text that names a deleted file: change it outside tests/ to name the Go test, in the lines given. Leave comments in tests/ helpers and fixtures: bash-tools-out and speed-run-out delete those files. The lines: internal/initproject/board.go:32.

**Done when:**
- git ls-files tests/init_test.sh tests/init_bounds_test.sh tests/doctor_test.sh prints nothing.
- git grep -nE '(^|[^a-z_])(init|init_bounds|doctor)_test\.sh' -- ':!board' ':!docs/port-leftovers' ':!scripts/test-map.tsv' ':!tests' ':!*testdata*' prints nothing.
- go test -count=1 -v -run 'Init|Templates|Written|Checks|Doctor' ./internal/initproject ./internal/doctor ./cmd/swarm passes and lists each new test.
- The PR body has one row for each moved case and each wiring test (the breaks above, one for each bullet at least): the break in the product code, and the FAIL lines of the bash test and of the Go test under that same break.
- The PR body lists each covered case of each bash file, one row a case, with the Go test that holds it (name and file:line), and each case with nothing left to check, with the grep that shows it.
- The PR body gives each new test's own seconds (go test -v), and the times of the go-checks-shard and go-checks-main jobs on this PR's head beside main's last run. No package's tests pass 5 min in one of them.
