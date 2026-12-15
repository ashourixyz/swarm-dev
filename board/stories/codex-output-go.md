---
kind: code
status: blocked
epic: port-conduct
port: true
depends_on: [readers-exit, port-story, port-merge]
needs: the epics this one waits on (readers-exit, port-story): this epic is planned ahead of them, so every story waits until they land
touches: [internal/codexreview/output.go, internal/codexreview/output_test.go, internal/codexreview/testdata/output/]
estimate_lines: 170
easy: false
---

# Go that nothing runs yet: what codex's output says

No deps in this epic or another. internal/codexreview/output.go, rule for rule from bin/swarm.sh:1276-1323: Limit (codex_limit: usage or rate from the last 5 lines, else unreachable), Unreachable (codex_unreachable: the last 50 lines' non-blank tail, CODEX_RECONNECTS reconnect lines in a row or a stream line; a missing log is not), Asked (the first CODEX_ASK_RE line, cut to 200 bytes), Why (codex_why: 'usage limit', 'rate limit' or the kind as it is), and the five regexes as constants (the variable-pattern check passes). Results are plain values (the kind as a string), so codex-after-go needs none of this file's types. Its files add no package comment (codex-prompt-go's prompt.go holds it) and prefix their test doubles with the file's name, so the six internal/codexreview stories merge in any order.

**Done when:**
- (1) Go tests from the bash's recorded outputs: the usage line with a curly and a straight apostrophe, the Foundry rate-limit line, the 429 line, a limit line quoted in a diff above the last 5 lines (no limit), three reconnects then a blank line, two reconnects then other output, a stream line, a missing log, an approval line of 300 bytes. (2) On a worktree copy without .git, a Go test goes red with Limit reading the whole log, with the blank lines counted as breaks in the reconnect run and with Asked not cut; the PR quotes the FAIL lines. (3) gofmt, go vet, go test ./... and the layer checks pass.
