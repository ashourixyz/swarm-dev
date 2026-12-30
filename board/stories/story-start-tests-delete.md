---
kind: code
status: ready
epic: bash-tests-delete
port: true
risk: high
depends_on: []
touches: [tests/epic_overlap_test.sh, tests/epic_reconcile_test.sh, tests/board_rel_test.sh, tests/sonnet_easy_test.sh, cmd/swarm/moved_story_command_test.go, cmd/swarm/brief_test.go:TestBriefEntry, cmd/swarm/role_test.go:TestRoleEntry]
estimate_lines: 300
---

# The bash tests of a builder start and of reconcile are gone

**Scope:**

- Delete the four bash tests named below (639 lines). Each has cases under **Write** that no Go test catches through the command. Names and line numbers are of main with #3162 and #3172 in it (3be885115). If a line moved, find the test by its name. Make every break in a copy of the worktree without `.git`.
- **Write** in a new cmd/swarm/moved_story_command_test.go, each test named TestMovedStoryCommand… (a moved_ file takes no other name), over movedAgentsNew (cmd/swarm/moved_agents_test.go:124)'s project:
- (1) From epic_overlap_test.sh: `story s` warns that s touches a file an open story of another epic touches, names that story and starts; `--strict` refuses and leaves no worktree, branch or agent. `--strict s` and `s --strict` are the same. Break: overlap (cmd/swarm/story.go:255) returns no clash; storyArgs (cmd/swarm/story.go:116) returns strict false.
- (2) From epic_overlap_test.sh: `story --strict s` also refuses, and starts nothing, when the clashing story is ready and its builder is open (xh), when herdr's agent list fails (xi), and when a story's touches cannot be read, such as a folder named stories/x.md (xo). Break: builderState (cmd/swarm/story.go:269) answers none; rows (cmd/swarm/story.go:260) drops its error.
- (3) From epic_overlap_test.sh: the line of a clash with a `costs: money` story says `(costs money)`. Break: costsMoney (cmd/swarm/story.go:276) answers false.
- (4) From epic_overlap_test.sh: `story --strict fix-main-<sha>` is refused for a story a planner wrote, and starts when events.tsv has the main-red line that fix_main writes. Break: fixMainWrote (cmd/swarm/story.go:218) is inverted.
- (5) From epic_reconcile_test.sh: a story built, closed with --drop and built again gets a worktree at origin's base as it is then, after main moved, with none of the first build's commits. Break: worktreeAdd (cmd/swarm/story.go:408) branches from HEAD.
- (6) From epic_reconcile_test.sh, with goal on and the board in the repo: the /goal text names the same story path as the brief, the worktree's docs/stories/<slug>.md. cmd/swarm/moved_story_start_test.go, which another plan adds, may check the goal of a story in another repo: that is not this case. Skip this only if it also has the board in the repo. Break: goal (cmd/swarm/story.go:322) names the main checkout's file.
- (7) From epic_reconcile_test.sh, in the same set-up with the review status not committed: once the PR merged, reconcile closes the builder, clears its worktree and both branches and pulls the story away, and exits 0; a second reconcile prints nothing and makes no herdr call. Harness: run (cmd/swarm/moved_close_test.go:210) as TestMovedCloseByReconcileAndOthers (cmd/swarm/moved_close_test.go:1149) uses it. Break: reconcile pulls before it closes the builder.
- (8) From epic_reconcile_test.sh (ru2, ru3), on the same harness: a story in review whose PR closed unmerged keeps its worktree and both branches while its builder is open, and while herdr's agent list fails. The harness's own cases are all merged PRs. Break: builderState (cmd/swarm/reconcile.go:221) answers none.
- **Write** in the entries' own tests:
- (9) From board_rel_test.sh, in TestBriefEntry (cmd/swarm/brief_test.go:34): with SWARMDEV_BOARD_REL empty (board_dir = .) and the board in the repo, the brief says `Delete stories/s1.md`. Break: BoardRel (cmd/swarm/brief.go:69) is fixed at docs/.
- (10) From sonnet_easy_test.sh, in TestRoleEntry (cmd/swarm/role_test.go:21): with sonnet_share = 1, `_role` of an `easy: true` code story prints code-sonnet, and with 0 it prints code. Break: cmd/swarm/role.go:64 hands on 0.
- **Go has it.** One row for each rule, with the Go test that holds it:
- epic_overlap_test.sh: who clashes and each wording, with (1) to (3): TestOverlapCheckPlain (internal/touchesrows/overlap_test.go:54), TestOverlapCheckStrict (internal/touchesrows/overlap_test.go:73), TestOverlapCheckUnread (internal/touchesrows/overlap_test.go:100).
- epic_overlap_test.sh: whether a builder is open: TestBuilderState (internal/agentnames/builder_test.go:31).
- epic_overlap_test.sh: a refusal starts nothing, with (1) and (2): TestBuildRefusals (internal/story/build_test.go:302). A bad argument: TestStoryRefusals (cmd/swarm/story_test.go:14).
- epic_overlap_test.sh: which slugs are fix-main's: TestFixMainSlugExitAndLine (cmd/swarm/fix_main_slug_test.go:23).
- epic_overlap_test.sh: how touches parse: TestFilesMatchPython (internal/touchesrows/files_compare_test.go:112), TestRowsAsBashRecorded (internal/touchesrows/rows_test.go:57). How two compare: TestOverlapComparesWholeParts (internal/touchesrows/clash_test.go:39), TestOverlapSkipsListFiles (internal/touchesrows/clash_test.go:9).
- epic_reconcile_test.sh: what each close counts: TestMovedCloseEscalates (cmd/swarm/moved_close_test.go:902), TestMovedCloseCauses (cmd/swarm/moved_close_test.go:982). What it clears: TestMovedCloseBuild (cmd/swarm/moved_close_test.go:686).
- epic_reconcile_test.sh: what reconcile does with a merged PR: TestBuildRecorded (internal/reconcile/build_test.go:307), TestMovedCloseByReconcileAndOthers.
- epic_reconcile_test.sh: what it does with one closed unmerged, with (8): TestBoardRecorded (internal/reconcile/board_test.go:274).
- epic_reconcile_test.sh: the Delete line of a brief: TestStoryBriefCleanup (internal/brief/story_test.go:81).
- board_rel_test.sh: the board's folder inside the repo: TestBuildMatchesBash (internal/frame/build_test.go:99), TestBoardAsTheBashRecorded (internal/initproject/board_test.go:102).
- sonnet_easy_test.sh: which stories the share picks, with (10): TestRole (internal/story/story_test.go:321).
- Leave internal/fixmain/fixmain_test.go:12, which another plan edits.

**Done when:**
- `git ls-files tests/epic_overlap_test.sh tests/epic_reconcile_test.sh tests/board_rel_test.sh tests/sonnet_easy_test.sh` prints nothing, and `git grep -nE '(^|[^a-z_])(epic_overlap|epic_reconcile|board_rel|sonnet_easy)_test\.sh' -- . ':!board' ':!docs/port-leftovers' ':!scripts/test-map.tsv' ':!tests/dropped_holds_cases'` prints only lines in the files the scope says to leave (internal/fixmain/fixmain_test.go) or in a bash test another story of this epic deletes.
- The PR has a table for each deleted file with one row for each rule or case it checks: the Go test and case that holds it, or the reason its subject is gone. Checks that one Go case holds share a row (a row for each `ok` line would pass GitHub's 65,536 characters). A check in no row, or one no named test holds, fails this: write it in Go, or keep the file and say so.
- Each case under **Write** has, for each break the scope gives it, two FAIL lines in the PR: the bash file's, run in the copy before the file goes, and the new Go test's. Where the scope says the bash never checked it, the Go FAIL line alone.
- Each row under **Go has it** has one break of its rule in the PR and the FAIL line it gives in a test the row names. Where the bash ran a swarm.sh command and the row's tests are all outside cmd/swarm, it also has the FAIL line of a cmd/swarm test once the command's call of that rule is cut (rows behind one call share that break; an entry the scope says nothing calls needs none). A break the bash catches and no Go test does is a case to write here. If such cases take the new Go past 300 lines, stop and tell the lead, who splits the story.
- `gofmt -l .` prints nothing, and go vet, errcheck, `make check`, go test over each changed package and `scripts/select-tests.sh --run` pass. No product code changes.
- The PR body gives each new test's own seconds (`go test -v`), and the times of the go-checks-shard and go-checks-main jobs on this PR's head beside main's last run. No package's tests pass 5 min in one of them. If the new tests would take one past it, stop and say so: the lead adds a shard to .github/workflows/go.yml.
