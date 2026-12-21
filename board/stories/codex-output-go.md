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

No deps in this epic or another. internal/codexreview/output.go, rule for rule from bin/swarm.sh:1094-1146 and :1058: Limit (codex_limit: usage or rate from the last 5 lines, else unreachable), Unreachable (codex_unreachable: the last 50 lines' non-blank tail, CODEX_RECONNECTS reconnect lines in a row or a stream line; a missing log is not), Asked (the first CODEX_ASK_RE line, cut to 200 bytes), Why (codex_why: 'usage limit', 'rate limit' or the kind as it is), Findings (codex_findings: how many lines of a file match CODEX_FINDING_RE, 0 with none, and no count when the file cannot be read), and the six regexes as constants (the variable-pattern check passes). Results are plain values (the kind as a string), so codex-after-go needs none of this file's types. Its files add no package comment (codex-prompt-go's prompt.go holds it) and prefix their test doubles with the file's name, so the six internal/codexreview stories merge in any order.


Re-read (2026-12-21, reread-port-conduct, main a77cdb52): codex_findings and CODEX_FINDING_RE are new (bin/swarm.sh:1058, :1095-1099): codex-review counts the finding lines of codex's log, or of the fallback's file, for the findings= field of its own events.tsv line, and a file it cannot read gives no count, which event_fields writes as findings=-. Findings is that count, a plain int and an ok flag.

**Done when:**
- (1) Go tests from the bash's recorded outputs: the usage line with a curly and a straight apostrophe, the Foundry rate-limit line, the 429 line, a limit line quoted in a diff above the last 5 lines (no limit), three reconnects then a blank line, two reconnects then other output, a stream line, a missing log, an approval line of 300 bytes. (2) On a worktree copy without .git, a Go test goes red with Limit reading the whole log, with the blank lines counted as breaks in the reconnect run and with Asked not cut; the PR quotes the FAIL lines. (3) gofmt, go vet, go test ./... and the layer checks pass.
- Go tests from the bash's recorded outputs: Findings on a log with two `- [P1] ` lines and an indented `  - [P3] `, on one whose only near matches are a `- [P4] ` line and a mid-line `- [P1] ` (0), and on a missing file (not ok). On a worktree copy without .git one goes red with the leading-blank allowance dropped; the PR quotes the FAIL line.
