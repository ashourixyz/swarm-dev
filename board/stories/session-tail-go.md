---
kind: code
status: blocked
epic: helpers-panes
costs: none
port: true
depends_on: [helpers-shared-base, helpers-shared-report]
needs: Nothing from helpers-shared: report.MergeTime and Store.Stat are on main.; helpers-shared-base (the store file methods, go-store-files) and helpers-shared-report (report.session_log in Go, go-report-logs): this epic is planned ahead of them, so every story waits until both land
touches: [internal/sessiontail/mtime.go, internal/sessiontail/mtime_test.go, internal/sessiontail/compare_test.go]
estimate_lines: 220
easy: false
---

# session_mtime.py's rules run as Go, with no caller, under a comparison test

No deps. New rules package internal/sessiontail: OwnWork, LastWork and Newest, session_mtime.py's rules (:4-50), rule for rule. It reads through a reader interface it declares itself: ReadTail with store-session-reads' signature, and Stat as iface.Store has it (internal/iface/iface.go:53), so the store satisfies it with no glue once store-session-reads lands. LastWork reads the log from its end in blocks of 64 KB, four times larger each pass, splitting on newlines alone (U+2028 stays inside a string). It reads a timestamp with report.MergeTime (on main), and dates an entry with none, or with no offset, by the log's mtime. A comparison test runs session_mtime.py's last_work and newest and the Go over the same logs, reading the test's own files through a test reader. Nothing calls the Go: it lands first because the rules and both callers together pass 300 lines (docs/port/README.md:131). session-mtime-binary then switches both of session_mtime.py's callers and deletes it with this comparison test, in one PR, so no PR leaves the Go and the Python both in use.

**Done when:**
- (1) The comparison test passes over: newest own work a tool result, a log ending on a compaction summary, a synthetic assistant message, an entry with no timestamp, a line cut at the 64 KB block edge, a U+2028 inside a string, a subagents/ log newer than the main one, a log removed after the glob. (2) It goes red when LastWork alone counts a compaction summary, and when session_mtime.py's last_work alone does, each shown on a worktree copy without.git. (3) internal/layers' checks pass: the package reaches files only through the interface.
