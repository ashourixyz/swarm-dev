---
kind: code
status: blocked
epic: port-guard
risk: high
port: true
depends_on: [readers-exit, port-merge, port-upgrade]
needs: the epics this one waits on (readers-exit, port-merge, port-upgrade): this epic is planned ahead of them, so every story waits until they land
touches: [internal/guard/verdict.go, internal/guard/verdict_test.go, internal/guard/pytext.go, internal/guard/pytext_test.go, internal/guard/testdata/verdict.json]
estimate_lines: 290
easy: false
---

# Go that no hook runs: the guard's refusals, their messages, its table of forms, and Python's text classes

Needs no story. risk high: the merge guard. internal/guard/verdict.go. Blocked (outcome kind merge-blocked) and Unsafe (guard-blocked) are Go error types. Their messages are byte for byte the Python's: MESSAGE, and `merge-guard: blocked (<form>). <fix>.`, plus `Run it as:` and the rewrite on lines of their own when there is one. The table of the guard's Unsafe forms, each with its fix text and whether it loses work. Forms that lose work: `cd before ;`; `git <sub> in the main checkout` for checkout, switch, restore, stash, clean and reset; `git <sub> would drop work in the main checkout` for reset --hard, restore and clean; `git checkout over uncommitted changes`; and pattern-kill, which can end another session's process (the epic's Done when 7). Forms that do not: `gh pr checks loop` and `make test with no TESTS`. An Unsafe can be made only from a table entry, so no rule raises a form the table lacks (rules.md: close the class at the type). cd_rewrite: RE2 has no look-behind, so LONE_AMP is code, and SIMPLE_CD is matched whole. kills_others with BY_NAME; its `0|-\d+` is \p{Nd}. internal/guard/pytext.go is the package's one copy of Python's text rules that Go and RE2 spell otherwise: PySpace (str.isspace: unicode.IsSpace plus U+001C to U+001F), PyStrip (str.strip()), and the \s, \S, \w and \W classes and \b, spelled out for RE2 patterns. cd_rewrite and BY_NAME use them here; pg-merge-rules-go, pg-loss-rules-go and pg-run-go use them for RAW, check's and guard's strip, and FIELD. Wave 1 shares the package with six other stories: every test helper and fake this story adds is named for its file, and it uses none from a story it does not depend on. Go tests over internal/guard/testdata/verdict.json, recorded from the Python: each message, cd_rewrite's and kills_others' cases, and each class over U+001C, U+00A0, U+2028, a non-ASCII letter and \v. The PR body carries the recording script verbatim and names the python3 version it ran. Break points: cd_rewrite taking a rest with a lone &; kills_others missing `-s 9 -1`; PySpace missing U+001C; the \w class read as ASCII.

**Done when:**
- (1) go test ./internal/guard/ passes, each message and case as the Python gave it; gofmt -l . prints nothing; go vet ./... and go test ./internal/layers/ pass. (2) The recording script, rerun on the PR's base tree, writes testdata/verdict.json byte for byte. (3) On a copy of the package, each break point turns a named case red; the PR quotes the FAIL lines.
