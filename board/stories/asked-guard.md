---
kind: code
status: later
epic: merge-asked
risk: high
depends_on: [stage3-exit]
needs: "stage3-exit: the last stage-3 port patch cut, so this feature merges into the minor (docs/reference-merging.md:1723, HLD:484); through it, port-guard is done (board/stories/stage3-exit.md:6): pg-switch's hook runs the binary's _guard, pg-call-go's Rule, register and Call.Agent, pg-merge-rules-go's raw, and pg-run-go's Run and StoriesOnly. asked-go's **You:** step: the user confirms this home for the rule before the lead sets this story going"
touches: ["internal/guard/asked.go", "internal/guard/asked_test.go", "internal/guard/rules.go:Rule", "internal/guard/run.go:Run StoriesOnly rules", "internal/guard/run_test.go:asked rule StoriesOnly case", "tests/merge_guard_test.sh:asked cases", "docs/reference-merging.md:merge guard --asked line", "AGENTS.md:Rules guard --asked line"]
estimate_lines: 160
easy: false
---

# The guard refuses the word --asked in an agent's session, in and out of a swarm project

Needs stage3-exit: the last port patch is cut, so this feature merges into the minor.
Through it, port-guard is done (board/stories/stage3-exit.md:6), so this needs:
- pg-switch: hooks/merge-guard.sh runs the binary's `_guard`, so a rule registered in internal/guard is the guard;
- pg-call-go: Rule, register and Call.Agent (SWARM_AGENT in the hook's own environment, which a command cannot clear);
- pg-merge-rules-go: raw, RAW over the code with QUOTING's quotes and backslashes removed;
- pg-run-go: Run, and StoriesOnly for an agent's call outside every swarm project.
It has no depends_on on pg-switch: stage3-exit already waits on port-guard.

Written `later`. The epic's Your part makes the guard's home the user's decision (contradiction 10). The lead chose the default, the Go guard after port-guard, and asked-go's **You:** step has the user confirm it. On that answer the lead sets this story `blocked`, or rewrites it for the home the user picks.
Carve-out (HLD:474): it changes internal/guard, so the plan's board PR lists it.

The rule:
- internal/guard/asked.go registers, from its own init, a rule that fails closed. With Call.Agent set, a call whose raw text holds `--asked` is Blocked, as a merge-blocked call is, with its incident line. So `--asked-file` is caught too.
- It matches over pg-merge-rules-go's raw, the whole code with quotes and backslashes removed, in one string match. So `--as''ked`, `--as\ked`, and the same inside a `bash -c "..."` or `eval '...'` argument are caught, though Parse keeps a -c or eval argument as one word with its inner quotes (board/stories/pg-parser-go.md). It needs no walk over words and no recursion of its own.
- It reads every command, whatever program the word goes to: swarm.sh merge, the binary run by path, `HERDR_ENV= ...`, `env -u HERDR_ENV ...`, a `$( )`, and a grep or echo that only mentions the word. The HLD refuses the word (HLD:268), not only a merge.
- With Call.Agent unset (the lead's session) it abstains on every call. The guard's other rules still judge the call as today.
- Refusal: `merge-guard: --asked merges past the user's holds, and only the lead runs it; to write the word, put it in a file (the Write tool, git commit -F, gh --body-file)`.

It runs under StoriesOnly too:
- pg-run-go's Run, outside every swarm project, reads an agent's call through its Board, sets StoriesOnly, and runs no fail-closed rule (board/stories/pg-run-go.md). An agent whose story has `repo:` set elsewhere is outside every swarm project, so there its --asked would pass.
- So Rule (internal/guard/rules.go) gains one field saying the rule runs under StoriesOnly too, and Run (internal/guard/run.go) runs each fail-closed rule that sets it there, and no other fail-closed rule. A refusal there logs to the board, as Run's StoriesOnly refusals do.
- The asked rule sets it. The merge rule does not, so Run under StoriesOnly still skips it, as today.
- An error from the asked rule under StoriesOnly refuses a call that says merge, as a fail-closed rule's error does in a project.

It is the second check after merge's pane check (asked-flag's CallerIn.Asked), not a wall: a word built at run time from two halves gets past it (HLD:428).

Docs:
- docs/reference-merging.md: a line in the guard paragraph (:1150-1167), after `Outside a swarm project the guard allows everything else, ...`: in an agent's session, in a swarm project or out of one, the guard refuses any command that holds the word `--asked`.
- AGENTS.md: a new line right after `The guard also refuses these for an agent: ...` (:69), never a longer :69: the guard refuses an agent's command that holds the word `--asked`, in or out of a swarm project.

Once this machine's plugin holds this rule, a command with the word --asked is refused in an agent's session. Write the word only in files (the Write tool, `git commit -F`, `gh pr create --body-file`), and keep it out of the PR title.
Mutation proofs on a worktree copy without .git.

**Done when:**
- (1) go test ./internal/guard/, the rule alone, with Agent set, blocks each of:
  - `swarm.sh merge --asked-file f <url>`
  - `HERDR_ENV= swarm.sh merge --asked-file f <url>` and `env -u HERDR_ENV swarm.sh merge --asked-file f <url>`
  - `bash -c 'swarm.sh merge --asked-file f <url>'`
  - `bash -c "swarm.sh merge --as''ked-file f <url>"` and `eval 'swarm.sh merge --as\ked-file f <url>'`
  - `"$SWARMDEV_BIN" merge --asked-file f <url>` and `echo $(swarm.sh merge --as''ked-file f <url>)`
  - `grep -rn -- --asked docs/`
- (2) In the same test: with Agent unset the rule abstains on each form above. With Agent set it abstains on `swarm.sh merge <url>`. Rules() lists it among the fail-closed rules, with the StoriesOnly field set, and the merge rule without it.
- (3) go test ./internal/guard/, Run with the rules registered: an agent's call from outside every swarm project, with a Board holding .claude/swarm/config, that holds `--asked-file` is refused with the line and logs to the board. The same call with no SWARM_AGENT passes, and a `gh pr merge 1` from there still passes, as pg-run-go has it.
- (4) tests/merge_guard_test.sh asked cases, through hooks/merge-guard.sh:
  - With SWARM_AGENT set, each form of (1) is refused with the line and the guard's block exit, and an incident line is logged.
  - The same from outside every swarm project, with the agent's board, is refused and logs to that board.
  - With SWARM_AGENT unset, a lone `swarm.sh merge --asked-file f <url>` passes the guard. The joined and nested forms of (1) are still refused by the merge rule's own lines, never by the --asked line.
- (5) On a worktree copy without .git each goes red and the PR quotes the FAIL lines:
  - the rule reading only commands that run swarm.sh (the grep case)
  - Run skipping the rule under StoriesOnly (the outside case)
  - the match made over Parse's words, not raw (the `bash -c "--as''ked"` case)
  - the rule refusing with Agent unset (the lead's lone merge)
- (6) The doc lines are in. gofmt -l . prints nothing. go vet ./..., errcheck, go test ./... (internal/layers included) and scripts/select-tests.sh --run pass.
