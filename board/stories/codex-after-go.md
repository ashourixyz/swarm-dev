---
kind: code
status: blocked
epic: port-conduct
port: true
depends_on: [readers-exit, port-story, port-merge]
needs: the epics this one waits on (readers-exit, port-story): this epic is planned ahead of them, so every story waits until they land
touches: [internal/codexreview/after.go, internal/codexreview/after_test.go, internal/codexreview/testdata/after/]
estimate_lines: 170
easy: false
---

# Go that nothing runs yet: codex's kept tail, and what codex-review does after a run

No deps in this epic or another: internal/events and the store's whole-file write and rename are on main. internal/codexreview/after.go: KeepTail (codex_keep_tail, bin/swarm.sh:1155-1162: .swarm/codex/<story or base with unsafe bytes as dashes>.tail, the dated header and the last CODEX_TAIL_LINES lines, a private temp file renamed into place through iface.Store, a warning and never a failure) and After, the table codex_review runs after each run (:1000-1031), over plain inputs (exit code, limit kind, asked line, time left, the run's findings count): prompted, reviewed (with its findings count) or failed; the incident line and its text; one rate-limit retry when left >= CODEX_RETRY_SECONDS + FALLBACK_MIN_SECONDS, never a second; the fallback or the skip and its exit. The SWARM_ overrides are parameters, so internal/ names no SWARM_ name. Its files add no package comment (codex-prompt-go's prompt.go holds it) and prefix their test doubles with the file's name, so the six internal/codexreview stories merge in any order.


Re-read (2026-12-21, reread-port-conduct, main a77cdb52): a run that reviewed now ends `codex_end reviewed <findings>` (bin/swarm.sh:1010), so After's reviewed row carries the run's findings count, a plain input that codex-review-go fills from codex-output-go's Findings (none when the log cannot be read), for the entry's findings= field; this story still waits on neither. failed, prompted, skipped and off carry none.

**Done when:**
- (1) Go tests from the bash's recorded outputs: KeepTail's file for a story and for a base with a slash, and its warning when the folder cannot be written; After for each row of the table, the retry refused with too little left and on the second try. (2) On a worktree copy without .git, a Go test goes red with a second rate-limit incident logged on the retry, with the retry given at left = CODEX_RETRY_SECONDS alone, and with the tail written in place with no rename; the PR quotes the FAIL lines. (3) gofmt, go vet, go test ./... and the layer checks pass.
- Go tests: the reviewed row with a count of 2, with no count (an unreadable log), and the failed and prompted rows with no findings= at all. On a worktree copy without .git one goes red with the count put on the failed row; the PR quotes the FAIL line.
