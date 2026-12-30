---
kind: code
status: ready
epic: go-starter-tests
risk: high
depends_on: []
touches: [hooks/merge-guard.sh, internal/guard/hook_test.go, cmd/swarm/guard_hook_test.go, internal/guard/forms_file_test.go:formsFilePath, internal/guard/testdata/guard_lose_forms.txt, internal/guard/asked_test.go:comment, internal/guard/fields.go:comment, internal/guard/fields_test.go:comment, internal/guard/lossrules_test.go:comment, internal/guard/mergerules_test.go:comment, internal/guard/suite_test.go:comment, tests/merge_guard_test.sh, tests/guard_lose_forms_test.sh, tests/guard_lose_forms.txt, tests/hooks_json_test.sh, scripts/test-map.tsv:the guard_lose_forms.txt path, README.md:the guard with no binary, docs/reference-merging.md:the guard with no binary, docs/running.md:the guard with no binary]
estimate_lines: 430
---

# With no usable binary, merge-guard refuses by one short, stricter rule, and its tests are Go

**Scope:**

The user agreed on 2026-12-30: with no binary the hook refuses by a short, stricter rule in place of the word-by-word reader. It may refuse a harmless command until the binary is back; it never lets a merge through, and it refuses all that it refuses today.
hooks/merge-guard.sh goes from 231 lines to about 75. The word readers and in_project's git call (:52-188) go. Kept: today's command regex (:47-48); the lookup through bin/binary.sh (binary_find, binary_present, binary_source_tree), never a fetch or a build; `_guard merge|other <root>` with the caller's LC_ALL; a pass on exit 0 and the binary's own refusal (exit 2 with a `merge-guard: ` line); the four fixes of fix() (:200-210). Its header says why it cannot be Go: it must answer when there is no binary.
Reading the call, in LC_ALL=C, with bash's =~ alone:
- The command is the regex's match. No match means the call cannot be read: the whole input is then the text, as today.
- Letters are spelled with only separators between: J='([^[:alnum:]]|\\[bfnrtv])*', so quotes, backslashes and a line continuation do not hide a word. MERGE is m, e, r, g, e in either case joined by J, with no word edge.
- A lose-work word has edges: B='(^|[^[:alnum:]]|\\[bfnrtv])' before and E='([^[:alnum:]]|$)' after. kill has the end edge alone, since env -Spkill runs pkill.
The word given to a working binary is `merge` when MERGE is in the text. A working binary refuses a call it cannot read only when it is given `merge` (internal/guard/run.go, runError), so truncated input that says merge must reach it as `merge`.
The rule runs when the binary is missing, quarantined (binary_present returns 2), broken (exit 1, exit 2 with no `merge-guard: ` line, 126, 127, a signal) or cannot judge (exit 3). It refuses with exit 2, no events line, and one line: `merge-guard: the guard cannot run (<cause>), so <what> is refused: <fix>`. It refuses:
1. anywhere, a call it cannot read: no command string, or a \u escape in the command;
2. anywhere, a command in which MERGE matches;
3. in a swarm project: git and one of checkout, switch, restore, reset, stash or clean, in either order; cd with a ; anywhere after it; and, when SWARM_AGENT is set, as today, kill, killall or pkill.
A project is a .claude/swarm folder or a .git file (a linked worktree) at or above the call's cwd, found with [[ -e ]] and no git call. The cwd is made physical first with `cd -P` and `pwd -P`, as today (:117), so a symlink into a project counts. A cwd that is missing, relative, holds a backslash or cannot be entered counts as a project, and so does exit 3.
cwd and description are never part of the command: a path or a description that says merge must not refuse `swarm.sh version`, the fix itself.
Newly refused, all harmless, and listed in the PR: an agent's `kill 1234` and `kill $!`, `git reset --soft`, and a git command that has one of the six words anywhere. Still passed: `cat skills/x`, `ls src dst; pwd`, `abcd x; ls`, `cd sub && ls`, `make test`, `gh pr checks 1 --watch`, and the fixes `swarm.sh version`, `rm <root>/swarm`, `cd <root> && go build ./cmd/swarm`.
Tests, internal/guard/hook_test.go, which runs the real hook:
- each of the 75 cases of internal/guard/testdata/mergerules.json that wants `blocked` exits 2 with no binary; the quoted and backslashed spellings of merge (merge_guard l.284-328) and a merge split by a line continuation (backslash, newline) inside the word are refused
- each line of guard_lose_forms.txt, and every spelling guard_lose_forms_test.sh adds (its CASES list, the \_ \v \f loop, pgrep on a new line, env -S and its \c), is refused in a project and passes outside one
- `git stash` with a cwd that is a symlink into a project is refused; so is one from a linked worktree, and one with no cwd
- a call with a `timeout` field between command and description passes when harmless; the Still passed list passes, from a cwd whose path says merge and with a description that says merge
- truncated input that says merge exits 2 with a working binary (the test binary as SWARMDEV_BIN) and with none
- each cause gives one line that names it and its fix. With SWARMDEV_BIN set (a missing file, exit 1, exit 2 with no line, 3, 126, a signal) the fix is to set or unset SWARMDEV_BIN. With it unset, in a copied plugin root: an installed copy with no binary names `swarm.sh version`; a source checkout names `go build ./cmd/swarm`; a quarantined binary names its delete, then `swarm.sh version`. The hook skips the quarantine check when SWARMDEV_BIN is set (:215). The real mark (`xattr -w com.apple.quarantine`, macOS only) goes on an inert file with a NUL byte and no #!, never on a program; elsewhere the copy's BINARY_XATTR line in bin/binary.sh names a stub and OSTYPE=darwin24 is in the environment
- a 3 MB call and a 6,000-quote word each take under 2 s of CPU; stub gh, go and git log no call
- a stub binary gets the arguments, stdin and LC_ALL, and its exits 0, 1, 2 and 3 are read as above
- hooks/hooks.json parses as strict JSON; every command's file exists; its PreToolUse matcher names Bash and Monitor and runs merge-guard.sh; each agent-state.sh and user-caught-reminder.sh entry has a numeric timeout of 30 or more (all of hooks_json_test.sh)
- fieldsNameMax (internal/guard/fields.go:14) equals report.AgentNameMax
cmd/swarm/guard_hook_test.go, as no cmd/swarm test runs `_guard` over guard.Rules() (cmd/swarm/guard.go:46): hooks.json's own Bash command, with the test binary as SWARMDEV_BIN and a real git repo. A raw merge exits 2 and adds one incident line; `git reset --hard` over uncommitted work in the main checkout is refused; an agent's merge of another story's branch is refused; ls passes.
Deletes tests/merge_guard_test.sh (719 lines), tests/guard_lose_forms_test.sh (189) and tests/hooks_json_test.sh (58). tests/guard_lose_forms.txt moves to internal/guard/testdata/, where forms_file_test.go:15 then reads it; scripts/test-map.tsv:1294-1295, whose path is that file, go, or select-tests.sh fails on a path the tree lacks.
Covered already:
- merge forms and passes: TestMergeRules (internal/guard/mergerules_test.go:59)
- incident line: TestGuardLogsTheIncident (cmd/swarm/guard_test.go:138), TestRunRules, TestRunFillsTheCall (internal/guard/run_test.go:216,:277); slug, role, version: TestFieldsAsRecorded (fields_test.go:68), TestGuardVersionField (guard_test.go:166); project lookup: TestRunLookupCut (run_test.go:258)
- unreadable and 3 MB input with a binary: TestGuardInputGivesTheHooksClass (cmd/swarm/guard_input_test.go:105), TestGuardReadsABigCall (guard_test.go:309)
- lose-work forms, checks loops, make test: TestLossrulesRecorded (lossrules_test.go:175), TestLossrulesCdFromOutside (:335), TestCheckoutRecorded (checkout_test.go:285), TestVerdictCdRewrite (verdict_test.go:235); kills: TestStopKillRefusesStopSignals, TestStopKillPatternKill (stop_test.go:64,:265), TestLossrulesStopNumbers (lossrules_test.go:242)
- another story's branch: TestStoryMerge, TestStoryMergeRefusal (stackmerge_test.go:10,:79), TestGuardStackRefusalIsCheck, TestGuardStoriesOnly (guard_test.go:272,:210); --asked: TestAskedRefusesAnAgent, TestAskedAbstains (asked_test.go:30,:45), TestRunAsked (run_test.go:339)
- the brief's text: TestRules (internal/brief/rules_test.go:67); the form list in step: TestFormsFileInStepWithTable (forms_file_test.go:100)
Docs in this PR: README.md:192; docs/reference-merging.md:1327-1345; docs/running.md:325. Comments that name the deleted files: internal/guard/{asked_test,fields,fields_test,forms_file_test,lossrules_test,mergerules_test,suite_test}.go.
No test is named TestBashCompare or TestMoved*: the merge queue's macOS run skips those (.github/workflows/macos.yml:109,:120). Write each stub program under syscall.ForkLock, as writeExecutable does (cmd/swarm/main_test.go:59); cmd/swarm/exec_write_test.go checks every package.

**Done when:**
- With SWARMDEV_BIN naming no file, each of the 75 blocked cases of mergerules.json exits 2; and each cause in scope, by both routes (SWARMDEV_BIN set, and a copied root with it unset), exits 2 with one line that names that cause and that route's fix.
- The PR shows a FAIL line of a named Go test for each break: drop the separators; drop the \\[bfnrtv] arm; match lower case only; let a call with no command string pass; give a working binary `other` for a truncated call that says merge; take exit 3, or exit 2 with no merge-guard line, as a pass; walk the cwd as text, with no cd -P; read cwd or description as part of the command; drop one lose-work word; give kill a start edge; take cd's edges away; drop Monitor from hooks.json's matcher; set one timeout to "30"; leave one rule out of guard.Rules().
- For a merge split by a line continuation inside the word, with no binary, the PR shows the exit code of main's hook and the new hook's 2.
- Each command in the Still passed list exits 0 with no binary in a swarm project, and the PR lists each command that main's hook passes and the new one refuses, from merge_guard_test.sh's and guard_lose_forms_test.sh's own passing cases.
- Every spelling in the two deleted guard tests is in hook_test.go, or the PR names the covered row that holds it.
- git ls-files shows none of the three deleted tests; git grep of their names finds only board/, docs/port-leftovers/, scripts/test-map.tsv, recorded data and comments under tests/.
- wc -l hooks/merge-guard.sh is 80 or less, and shellcheck hooks/*.sh passes.
- make test TESTS="tests/guard_forms_test.sh tests/guard_binary_there_test.sh tests/live_logs_test.sh tests/doc_check_test.sh tests/port_swarm_names_test.sh" passes, for those of them still in the tree.
- go test ./internal/guard/ passes with /bin first on PATH (bash 3.2) on the builder's Mac, and in CI's go-checks on Linux.
- The PR gives the new tests' own seconds and the go-checks-shard times.
