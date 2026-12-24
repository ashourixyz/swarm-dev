---
kind: code
status: blocked
epic: port-guard
port: true
depends_on: [readers-exit, port-merge, port-upgrade]
needs: the epics this one waits on (readers-exit, port-merge, port-upgrade): this epic is planned ahead of them, so every story waits until they land
touches: [tests/guard_lose_forms.txt, tests/guard_lose_forms_test.sh, scripts/test-map.tsv:tests/guard_lose_forms.txt row]
estimate_lines: 150
easy: false
---

# Tests-only: a file of the commands that lose work, each refused by the guard as it runs today

Needs no story. Tests only, passing on the Python guard (P2 step 1). (1) New tests/guard_lose_forms.txt: one tab-separated line per lose-work form, and per git subcommand a form names: the form as the refusal names it, the session (lead or agent), where it runs (main: the project's main checkout; worktree: a story worktree) and the command. Lines: `cd before ;` (lead, main, `cd sub; ls`); `git <sub> in the main checkout` for checkout, switch, restore, stash, clean and reset (agent, main: `git checkout -b x`, `git switch -c x`, `git restore f`, `git stash`, `git clean -fd`, `git reset --hard`); `git reset --hard`, `git restore` and `git clean` `would drop work in the main checkout` (lead, main, with f changed and u untracked: `git reset --hard`, `git restore f`, `git clean -f`); `git checkout over uncommitted changes` (lead, worktree, `git checkout -- f` with f changed); and pattern-kill for `pkill -f x`, `killall x` and `kill $(pgrep x)` (agent, main), the kills the epic's Done when (7) names. Lines starting with # are comments. (2) New tests/guard_lose_forms_test.sh builds that scene under /tmp (no path may say merge, as merge_guard_test.sh's comment says), feeds each line to hooks/merge-guard.sh as hooks.json runs it (SWARM_AGENT=builder-x on agent lines), and wants exit 2, the first stderr line `merge-guard: blocked (<form>).` and one new events.tsv line whose outcome is `guard-blocked: <form>`. A line with an unknown session or place fails the test. (3) scripts/test-map.tsv maps tests/guard_lose_forms.txt to guard_lose_forms_test.sh, above the tests/** row (:1274).

Re-read (2026-12-24, reread-port-guard, main 07122aafa): the Python no longer holds the kill rules. kill_check asks the binary's `_kill-check` (hooks/merge-guard.sh:460-484), whose rule is internal/guard/stop.go's StopKill, and lets the call through with no binary to ask. So the three pattern-kill lines are refused only where the hook finds a binary: the test runs the hook with make test's SWARMDEV_BIN, as merge_guard_test.sh's kill cases do (:404-407). A break of the kill rule is a break of the Go, which make test in the copy builds. The file holds no line for `stop signal` or `merge of another story's branch`: neither loses work in the table's sense (pg-verdicts-go), and the no-binary wrapper must refuse every line here.

**Done when:**
- (1) tests/guard_lose_forms_test.sh, tests/select_tests_test.sh and tests/port_tests_list_test.sh pass through make test TESTS=. (2) On a worktree copy without .git: the hook's cd rule removed turns the `cd before ;` line red; check_git's agent rule removed turns the six `in the main checkout` lines red; main_drops returning [] turns the three `would drop work` lines red; internal/guard/stop.go's stopOthers always false turns the `kill $(pgrep x)` line red. The PR quotes the FAIL lines. (3) hooks/merge-guard.sh is unchanged.
- On a worktree copy without .git, StopKill's agent pkill and killall rule removed turns the `pkill -f x` and `killall x` lines red; the PR quotes the FAIL lines.
