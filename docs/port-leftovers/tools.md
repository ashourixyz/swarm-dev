# What the port's comparison tools and leftover bash are still for

*Surveyed 2026-12-29 on main d2f013fd7. Read-only: nothing listed here was deleted or changed.*

The list is [tools.tsv](tools.tsv), one row for each file, function or job in scope.
The user reads it and agrees it before any story deletes a thing.

## How to read the list

- A path with `#` is a part of a file: `#fx_<name>` is a fixture, `#<job>` a workflow job, `#<function>` a bash function.
  Its lines are counted inside its file's row as well, so the totals below give both sums.
- `seconds` is the file's time in CI's one full run on cb2cdbd1c (v0.50.1), from `.swarm/port-leftovers/bash-test-seconds.tsv`.
  `<1` is under a second. `-` is not measured: only a `tests/*_test.sh` file and two CI jobs have a time.
- `covered_by` is the Go test file and test name found for the same code, or the bash test, or `none`.
  A value that starts `maybe:` is the nearest test I found by the names in the fixture file's header and by file names. I did not read it, and it may not check the same behaviour.
  A deletion story treats a `maybe:` as `none` until it has read both tests, and writes the missing Go test first.
- `sure` is `checked` on 16 rows. On `tests/diff_fixtures_close.sh` I read both test lists by name.
  On 12 (the two workflows, two READMEs and eight tools in `scripts/` and `tests/`) no test pair applies, and I read the file's header and its readers.
  On the other three (`record.sh` under `internal/rung/testdata/diff/`, `internal/merge/testdata/contents/` and `internal/leadstop/testdata/started/`) the script was run on main and gave its recorded answers again.
  Every other row is `guess`: no body of a test pair was read, and the `covered_by` of a comparison fixture is the nearest Go test by name.
- A fixture file is `keep` when it holds a fixture that `tests/speed_list.txt` names, or a helper such a file calls.
  `tests/speed_run.sh` sources every `tests/diff_fixtures_*.sh`, so those 168 files stay for as long as the speed run does.
  If the user says the speed run goes too, the 168 become `delete` and nothing else in the list changes.
- A `delete` row's `why` names every reader found by `git grep -F` on its name that is not itself a `delete` row.
  The grep is in the PR. A reader that is a comment must still be edited, so the deletion story lists it in its `touches`.
- Files not in scope but named as readers (`tests/pr_base_test.sh`, `tests/stage_from_test.sh`, `tests/tag_run_test.sh`, `tests/board_only_test.sh`, `tests/dropped_holds_cases/*`, `tests/port_*_test.sh`, `scripts/stage-from.txt`, `scripts/test-map.tsv`) have no row.
  Each deletion that names one of them in `why` takes it into its own story.

## Totals by verdict

| Verdict | Rows | Lines, all rows | File-level rows | Lines, file-level rows |
|---|---|---|---|---|
| delete | 184 | 71,077 | 184 | 71,077 |
| keep | 546 | 116,198 | 502 | 115,088 |
| go | 3 | 1,639 | 3 | 1,639 |
| all | 733 | 188,914 | 689 | 187,804 |

- The file-level column leaves out the `#` rows, so no line is counted twice. It is the one to quote.
- Of the 184 file-level `delete` rows, 85 are comparison fixture files, 52 are `record.sh` scripts, 33 are in `tests/`, 5 in `scripts/allow/`, 5 in `scripts/`, 3 in `docs/port/` and 1 is a workflow.
- The 30 `delete` test files take 1,582 seconds in one full CI run, spread over 14 shards.
- The three `go` rows (`internal/adapter/store/store_test.go`, `internal/pyjson/compare_test.go`, `internal/pytext/compare_test.go`) start `python3` to get the answer they compare with. They should hold recorded answers instead.
- 52 `record.sh` scripts read bash that is gone, nearly all of it from `bin/lib/`, so none can record a bash answer again. The answers they recorded stay in `testdata/` for the Go tests.
  The other 14 take the removed bash from git history (`git show <tag or commit>:bin/lib/...`, or `:hooks/lead-stop.sh` for one), so they still run in a checkout that has that history. They are `keep`; deleting them freezes their goldens, which is the user's call.
- `bin/binary.sh` has 28 functions, all `keep`: it runs before any binary exists, and it keeps checking the digest and the attestation.
  Four could be shorter (`binary_go_want`, `binary_go_older`, `binary_copy_lists`, `binary_fallback`); the row says how.

## The order the deletions must go in

A file goes after everything that reads it. Each step is a PR of under 300 files, since `swarm.sh merge` refuses more.

1. `tests/nopy_*` (11 parts, the test, the list), with its entries in `scripts/test.sh`'s SLOW and SERIAL lists and the `Makefile`.
   Nothing but `diff_run.sh` stands under it, so it goes first.
2. The tests of the comparison run, which read the workflow and the scripts below and so go before them: `tests/diff_run_test.sh` (named on its own, as `diff_run_*_test.sh` does not match it), the other 15 `tests/diff_run_*_test.sh` files, `diff_allow_test.sh` and `diff_base_test.sh`.
   `tests/dropped_holds_cases/diff-run-*.case` and `allow-list.case` go with them, and their `inventory.tsv` rows.
3. `.github/workflows/diff-run.yml`, and its names in `scripts/board-only.sh`, `commands/swarm.md` and `tests/board_only_test.sh`.
   The merge gate waits on a `pull_request` workflow by what the base runs, so the workflow goes before the tools it calls.
4. `scripts/tag-run.sh`, `tag-run-pr.sh`, `stage-from.sh`, `stage-from.txt`, `diff-run-branches.sh`, `diff-run-result.sh`, with `tests/tag_run_test.sh`, `stage_from_test.sh` and `pr_base_test.sh`.
5. `tests/diff_run.sh` and `tests/diff_allow.py`, then `scripts/allow/` one stage folder to a PR (stage-3 is 116 files, the largest) and its README.
6. The 85 `delete` fixture files, in batches. The 168 kept files get their header comments about `diff_run.sh` edited in the same batches.
7. The 52 `record.sh` scripts whose bash is gone, with the comments in Go tests that say to run them.
8. `docs/port/exit-codes.tsv`, `sites.tsv`, `tests.tsv`, with `tests/port_sites_test.sh`, `tests/port_tests_list_test.sh` and the README's lines for them.

Each PR that deletes a test shows, as the epic requires, the behaviour it was the only check of with a Go test that fails when it breaks.
For the rows where `covered_by` is `none`, that means writing the Go test first.

## Required checks a deletion touches

The required checks are the eight in `.swarm/port-leftovers/required-checks.txt`. The comparison run (`diff-run`) and the speed run (`speed`) are not among them.

- `test`: touched by steps 1, 2 and 4. It passes when its 14 `test-shard` jobs do, and deleting 30 test files moves the weight between shards.
  `scripts/test.sh` splits by `SHARD=i/N`, so no change to the check is needed, but `tests/test_shard_test.sh` and the SLOW lists name the deleted files.
  The slowest shard took 411 seconds on v0.50.1.
- `shellcheck`: touched by every step that deletes a `.sh` file. It checks only the changed files on a PR, so it needs no change. It took 177 seconds.
- `go-checks`: touched only if a Go comment names a deleted path. No Go test reads a deleted file (the readers are comments), so a deletion changes the check's input and not its rules.
- `macos-tests`: not touched. Its subset names no `diff_`, `nopy_` or `speed_` file.
- `build-check`, `gitleaks`, `plugin-validate`, `zizmor`: not touched. `zizmor` lints fewer workflow files after step 3.

No deletion asks the user to take a check off GitHub's ruleset.
If the user later wants `diff-run` or `speed` off the merge gate in `internal/merge`'s test data, that is a change to what `swarm.sh merge` waits on and needs the user's yes.

## What is lost when the comparison run goes

It compared an old tree with the new one on 1,644 fixtures, and failed on any difference an allow entry had not agreed.
What would catch each loss:

- A change to what a command prints, writes or calls: the Go test next to the command, and the kept `tests/*_test.sh` files that run the real commands.
  The `covered_by` column names the nearest one. Where it says `none`, nothing catches it until a test is written.
- An unintended difference between releases: nothing. The allow lists were the record of each intended one, and a code review is what stays.
- A merge fixture that fails one run in ten (the `diff-run-repeat` job, 1,734 seconds on v0.50.0): nothing runs it ten times. A rerun of a red `test-shard` is the only look at it.
- A bash or Python program started where the port removed it (`tests/nopy_*`): the Go layer checks stop a rules package starting a process, but no check covers `bin/`, the hooks or the gh shim.
  A grep in `scripts/lint` for `python3`, `awk`, `sed`, `perl` and `curl` in `bin/` and `hooks/` would hold that.
- Every command having a fixture (the `covers` lines in `tests/nopy_test.sh`): nothing. `tests/doc_check_test.sh` checks the docs name only commands that exist, which is the reverse.
- A slower command or more process starts than the PR's base: the speed run still does it, while its 168 fixture files stay.

## What the survey did not do

- It did not read the body of a test pair. The 255 comparison fixture files and 733 rows rest on names, headers and `git grep`.
- It did not time the speed run or any fixture file. Only the 30 deletable `tests/*_test.sh` files and two CI jobs have a time.
- `tests/diff_fixtures_*.sh` rows list fixtures separately only where no Go or bash test was found by name (nine rows; the two files with no test found, `conflict_settle` and `unknown`, are `keep` until one is). The other 1,635 fixtures sit under their file's row.
- The Go test scope is the 18 `*compare_test.go` and `*_bash_test.go` files, the files that start `bash` or `python3` themselves, and those that name `record.sh` or recorded bash output or have a test named for `Record`, `Golden`, `Bash` or `Python`, or name both `bash` and one of `recorded`, `saved` or `golden` in the file.
  The Go list is a keyword sweep, so it can miss a file; it proposes no Go test for deletion, so a miss cannot lead to a wrong one, and a story that deletes one starts with its own grep.
  The last test is loose: it takes in some 250 Go files, most of them tests of Go code that only cite the bash it replaced. Those rows are `keep` and `guess`, and a story that deletes one reads it first.
  The rest of the 382 Go test files that name a `.sh` file are out: they run `bin/swarm.sh`, which stays as a starter.
