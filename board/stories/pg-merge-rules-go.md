---
kind: code
status: blocked
epic: port-guard
risk: high
port: true
depends_on: [pg-parser-go, pg-git-words-go, pg-verdicts-go, pg-call-go, pg-make-test-go, readers-exit, port-merge, port-upgrade]
needs: pg-parser-go: Parse and ErrTooDeep. pg-git-words-go: gh_words. pg-verdicts-go: Blocked, PyStrip and the \s, \w and \b classes. pg-call-go: Call, Rule and register. pg-make-test-go: ASSIGNMENT and the Python basename.; the epics this one waits on (readers-exit, port-merge, port-upgrade): this epic is planned ahead of them, so every story waits until they land
touches: [internal/guard/mergerules.go, internal/guard/mergerules_test.go, internal/guard/testdata/mergerules.json]
estimate_lines: 270
easy: false
---

# Go that no hook runs: the guard's merge rules, registered to fail closed

Needs pg-parser-go (Parse and ErrTooDeep), pg-git-words-go (gh_words), pg-verdicts-go (Blocked, PyStrip and the \s, \w and \b classes), pg-call-go (Call, Rule and register) and pg-make-test-go (ASSIGNMENT and the Python basename). risk high: the merge guard. internal/guard/mergerules.go: raw (RAW over the code with QUOTING's quotes and backslashes removed), text, check, check_cmd, check_gh and check_code. check strips the code with PyStrip and keeps the commands with words or bodies. The forms are `a merge written to a file`, `gh pr merge`, `gh api merge`, `swarm.sh merge joined to another command`, `a merge in <b> code` and `a merge fed to <b>`. Only three take a via suffix (` via eval`, ` via <shell> <flag>`): gh pr merge, gh api merge and swarm.sh merge joined. A nested check replaces the via; it never appends to it. A swarm.sh merge counts as joined with more than one command, a via, a nested command or a trailing &. Every word is checked as a command name, not only the first (`env gh pr merge 1`), and a first word in MENTIONS (echo, printf, grep, egrep, fgrep, rg) passes. check_code looks for the code flag only before the last word, so a lone `bash -c` is safe and nothing reads past the end. RAW's \b, \W and \s are Python's, through pg-verdicts-go's classes: a non-ASCII letter or \v next to gh or inside pulls/<n> reads as the Python reads it. check's own recursion through eval and `<shell> -c` stops at maxCheckDepth, a named constant, with ErrTooDeep (RecursionError). So a call nested too deep that says merge is refused with the check-failed line, as the Python's RecursionError is, and the hook cannot stall on it. Its init registers the rule as merge, failing closed. Go tests over internal/guard/testdata/mergerules.json: every merge case of tests/merge_guard_test.sh and each form above, recorded from the Python's check, plus a two-level `bash -c "eval ..."`, `env gh pr merge 1`, a lone `bash -c`, `\x1cgh pr merge 1`, and a non-ASCII letter and \v beside gh and inside pulls/<n>. The PR body carries the recording script verbatim and names the python3 version it ran. Break points: tee not read as a file write; a printf mention checked; a lone swarm.sh merge read as joined; the rule registered fail-open; RE2's own \b in RAW; the via appended across two levels; only args[0] checked; `bash -c` as the last word read past the end.

**Done when:**
- (1) go test ./internal/guard/ passes, each want as the Python gave it; Rules() lists merge as failing closed; a call nested past maxCheckDepth gives ErrTooDeep and never panics. gofmt -l . prints nothing; go vet ./... and go test ./internal/layers/ pass. (2) The recording script, rerun on the PR's base tree, writes testdata/mergerules.json byte for byte. (3) On a copy of the package, each break point turns a named case red; the PR quotes the FAIL lines.
