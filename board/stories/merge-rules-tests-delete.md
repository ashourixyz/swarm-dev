---
kind: code
status: ready
epic: bash-tests-delete
port: true
risk: high
depends_on: []
touches: [tests/merge_rules_test.sh, tests/merge_rules_own_release_test.sh, cmd/swarm/moved_merge_rules_test.go, Makefile:SLOW]
estimate_lines: 240
---

# The bash tests of what merge and a release may merge are gone

**Scope:**

- Delete the two bash tests named below (755 lines). Their rules have Go tests over stand-ins. The cases under **Write** are the ones where nothing shows that `swarm.sh merge` asks the rule, so write them first. Names and line numbers are of main with #3162 and #3172 in it (3be885115). If a line moved, find the test by its name. Make every break in a copy of the worktree without `.git`.
- **Write** in a new cmd/swarm/moved_merge_rules_test.go, each test named TestMovedMergeRules… (a moved_ file takes no other name). (1) to (4) use movedMergeGatesNew (cmd/swarm/moved_merge_gates_test.go:77), releaseOrigin (:1400) and release (:1409); its onCall hook lets main move in the middle of a run. Use the harness as it is; what a case needs beyond it goes in this file.
- (1) From merge_rules_test.sh: a `kind: lead` story's PR that `swarm.sh review` listed is merged by `swarm.sh merge`. Break: review refuses a `kind: lead` story.
- (2) From merge_rules_test.sh: main moves on origin after the head's checks are read, to a commit the release check refuses (bin/x.sh changed, no docs). `merge --release` says origin/main moved, refuses and makes no `pr merge` call. Once direct, with ReleaseMoved (cmd/swarm/merge_branch.go:108) returning "" as the break. Once with a merge queue on the base, with Moved (cmd/swarm/merge_branch.go:69) returning ""; the bash has no queue case, so that break needs the Go FAIL line alone.
- (3) From merge_rules_test.sh: two refusals through `merge --release`, each with no `pr merge` call: a patch bump while a change since the tag is not from a `fix: true` story, and a bump while bin/ changed and no doc did. Break: releaseCheck (cmd/swarm/merge_front.go:252) drops the error.
- (4) From merge_rules_own_release_test.sh:323: `merge --release --upgrade` whose merge commit's first parent is not the base the check read logs `unchecked:` with both commits, prints a `refused:` line, and runs no claude and no upgrade. Break: ReleaseParent (cmd/swarm/merge_tail.go:94) returns "", 0.
- (5) From merge_rules_own_release_test.sh, on TestMovedMergeAfterACoveredReleaseUpdatesThePlugin (cmd/swarm/moved_merge_after_test.go:963)'s world: `merge --release --upgrade` starts one upgrade in each project with agents, and that upgrade's PATH has the new copy's bin first and no old bin/gh-shim. Break: the yes of --upgrade is not handed on (cmd/swarm/merge_tail.go:55); Path skips plugin.ReleasePath (cmd/swarm/release_upgrade.go:82).
- (6) From merge_rules_own_release_test.sh: with no --upgrade and a terminal, `merge --release` asks `Move the running agents onto v<version> now? [y/N]`; `n` starts no upgrade and says so, `y` starts one in each project. bin/swarm.sh hands the terminal over as SWARMDEV_STDIN_TTY=1 (cmd/swarm/merge.go:63), so the run needs that variable and the answer on stdin, and no pty. Break: Terminal (cmd/swarm/release_upgrade.go:88) is false.
- **Go has it.** One row for each rule, with the Go test that holds it:
- merge_rules_test.sh: a story not in review, a PR no story lists, a done story then an epic in review: TestRouteAsBash (internal/merge/route_test.go:455).
- merge_rules_test.sh: --board's outside files, renames, unlisted files and other repo: TestRouteAsBash.
- merge_rules_test.sh: --release's one file, repo and base: TestRouteAsBash.
- merge_rules_test.sh: which events each route logs: TestAfterRouteBoardReadyTell (internal/merge/afterroutes_test.go:105), TestAfterRouteRelease (internal/merge/afterroutes_test.go:172), TestAfterRouteFinish (internal/merge/afterroutes_test.go:143).
- merge_rules_test.sh: merge_protected on, off and code, with and without a grant: TestMovedMergeGatesProtected (cmd/swarm/moved_merge_gates_test.go:753), TestProtectedHoldGrant (internal/merge/protectedhold_test.go:326).
- merge_rules_test.sh: the version, and what else plugin.json changed: TestCheck (internal/release/check_test.go:442).
- merge_rules_test.sh: the retro gate: TestCheck, TestRetroDone (internal/release/retro_test.go:292).
- merge_rules_test.sh: merge = human with a release grant over every story since the tag: TestCheck, TestGrant (internal/release/grant_test.go:372).
- merge_rules_test.sh: the step order, with no dropped-lines check on --release: TestRunOrder (internal/merge/run_test.go:257).
- merge_rules_test.sh: the docs gate and its `Docs: none` forms, with (3): TestDocs (internal/release/docs_test.go:99), TestDocsNone (internal/release/docs_test.go:81).
- merge_rules_test.sh: the tag reads: TestTag (internal/release/tag_test.go:208), TestOriginTagReadKeeps (internal/release/origintag_test.go:224).
- merge_rules_test.sh: the base moves during the check: (2) alone. TestReaderRelease (cmd/swarm/reader_release_test.go:141) and TestReaderReleaseMovedFetches (cmd/swarm/reader_release_test.go:178) run the _reader form, not merge, so they do not count as its cover.
- merge_rules_test.sh: the patch gate, a change from no `fix: true` story and tests-only, with (3): TestNonFixChange (internal/release/nonfix_test.go:612), TestJudgeChange (internal/release/nonfix_rules_test.go:417).
- merge_rules_test.sh: the patch gate, a port story's unlisted tests/ file: TestPortUnlisted (internal/release/nonfix_rules_test.go:542). A Patch-touches line: TestPatchTouches (internal/release/nonfix_rules_test.go:765), TestCheckPrintsPatchTouches (internal/release/nonfix_rules_test.go:839).
- merge_rules_own_release_test.sh: the marketplace then the plugin is updated, one upgrade a project, the restart line: TestUpgrade (internal/release/upgrade_test.go:322) (upgrade.json).
- merge_rules_own_release_test.sh: an upgrade that hangs, fails or finds another running, a failed plugin update, no install or two: TestUpgrade, TestInstalledAsPluginInstalledAnswered (internal/plugin/install_test.go:109).
- merge_rules_own_release_test.sh: each answer to the question, and the quoting of the printed command: TestUpgradeConfirmedRaw (internal/release/upgrade_test.go:486), TestUpgradeQuote (internal/release/upgrade_test.go:569).
- merge_rules_own_release_test.sh: --upgrade without --release: TestRouteAsBash, TestRouteParseAskedRefused (internal/merge/route_test.go:509).
- merge_rules_own_release_test.sh: the list of projects with agents: TestAgentProjects (internal/release/agents_test.go:102).
- merge_rules_own_release_test.sh: a release asset missing or still open, prerelease elsewhere, a draft: TestConfirmed (internal/release/confirm_test.go:124), TestFilesBash (internal/release/files_bash_test.go:39).
- merge_rules_own_release_test.sh: a tag ahead or diverged: TestConfirmed, TestCheckCompare (internal/release/check_test.go:490).
- merge_rules_own_release_test.sh: files that arrive on a later poll: TestUpgradeWait (internal/release/upgrade_test.go:540).
- merge_rules_own_release_test.sh: how the merge commit's parent is read and said, with (4): TestMergeAfterStepsRelease (cmd/swarm/merge_after_steps_test.go:234), TestReaderReleaseReadsParent (cmd/swarm/reader_release_reads_test.go:82).
- merge_rules_own_release_test.sh: --merge when squash is off: TestMovedMergeGatesReleaseQueue (cmd/swarm/moved_merge_gates_test.go:1448).
- **Also:** take both files out of `SLOW` in the Makefile (:34) and out of the comment over it (:24), or tests/test_shard_test.sh goes red: it wants every name in SLOW to be a file.
- Leave the comments that name these files in tests/merge_fixture.sh, tests/merge_test.sh, tests/diff_fixtures_release_gates.sh and tests/select_tests_test.sh: other plans delete those files.

**Done when:**
- `git ls-files tests/merge_rules_test.sh tests/merge_rules_own_release_test.sh` prints nothing, and `git grep -nE '(^|[^a-z_])(merge_rules|merge_rules_own_release)_test\.sh' -- . ':!board' ':!docs/port-leftovers' ':!scripts/test-map.tsv' ':!tests/dropped_holds_cases'` prints only lines in the files the scope says to leave (tests/merge_fixture.sh, tests/merge_test.sh, tests/diff_fixtures_release_gates.sh, tests/select_tests_test.sh) or in a bash test another story of this epic deletes.
- The PR has a table for each deleted file with one row for each rule or case it checks: the Go test and case that holds it, or the reason its subject is gone. Checks that one Go case holds share a row (a row for each `ok` line would pass GitHub's 65,536 characters). A check in no row, or one no named test holds, fails this: write it in Go, or keep the file and say so.
- Each case under **Write** has, for each break the scope gives it, two FAIL lines in the PR: the bash file's, run in the copy before the file goes, and the new Go test's. Where the scope says the bash never checked it, the Go FAIL line alone.
- Each row under **Go has it** has one break of its rule in the PR and the FAIL line it gives in a test the row names. Where the bash ran a swarm.sh command and the row's tests are all outside cmd/swarm, it also has the FAIL line of a cmd/swarm test once the command's call of that rule is cut (rows behind one call share that break; an entry the scope says nothing calls needs none). A break the bash catches and no Go test does is a case to write here. If such cases take the new Go past 300 lines, stop and tell the lead, who splits the story.
- `make test TESTS=tests/test_shard_test.sh` passes with both names out of SLOW, and fails with one of them put back.
- `gofmt -l .` prints nothing, and go vet, errcheck, `make check`, go test over each changed package and `scripts/select-tests.sh --run` pass. No product code changes.
- The PR body gives each new test's own seconds (`go test -v`), and the times of the go-checks-shard and go-checks-main jobs on this PR's head beside main's last run. No package's tests pass 5 min in one of them. If the new tests would take one past it, stop and say so: the lead adds a shard to .github/workflows/go.yml.
