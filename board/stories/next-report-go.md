---
kind: code
status: blocked
epic: port-next
port: true
depends_on: [foundation-exit, port-release-gates]
needs: the epics this one waits on (foundation-exit, port-release-gates): this epic is planned ahead of them, so every story waits until they land
touches: [internal/next/report.go, internal/next/report_test.go, internal/next/testdata/report/]
estimate_lines: 280
easy: false
---

# Go that nothing runs yet: next_report's order, next_seen and the unlisted PRs

Needs nothing from a story: the step, conduct_ready, the queued lines, the window and the idle lines come in as funcs in ReportDeps. Adds internal/next/report.go, rule for rule from bin/lib/board.sh:1030-1180: Report, next_report's order (the step's two lines; conduct_ready's lines then the queued: lines after the why, only after a wait step or a no-agent step with a conductor running; the step's 3rd and later lines; release-held:; unlisted:; the skipped line; the idle lines), written once, a write error dropped; Seen, next_seen (.swarm/lead/next-seen through a temp file and a rename, the same lines, only under HERDR_ENV=1); Unlisted, unlisted_prs (gh pr list through iface.CodeHost under the report's window, its URL and head checks as the inline python3 makes them, UNLISTED_LIMIT, the prs: of every story and epic); and Lines, next_lines for status. Unlisted's gh call is the one next makes today, so next makes no more gh calls. Unexported names start with report. Its cases are its own Go testdata, with wants recorded from the bash, so it waits on no fixture story.

From the plan PR's codex pass: next_report collects the queued: rows unconditionally (queued="$(next_queued)" in bin/lib/board.sh); only conduct_ready is limited to the wait and no-agent steps. Keep that split, so a working conductor's queued rows print after any step.

**Done when:**
- With a conductor working and a plan-epic step, next still prints that conductor's queued: rows, in a stand-in test.
- (1) The Go test passes, each want as the bash gave it: queued lines after a wait and after a no-agent step with a conductor running, none after a gate step; conduct_ready's lines placed after the why; a 3rd step line after them; release-held:; unlisted lines for a listed and an unlisted PR, gh failing and a cut; the skipped line; idle lines last; a write error dropped; next-seen written only under HERDR_ENV=1 and keeping only the lines the read still has.
- (2) On a worktree copy without .git, it goes red when the queued lines print after a gate step, when Seen keeps a line no-agent dropped, and when an unlisted URL with a space passes. The PR quotes the FAIL lines.
- (3) go test ./..., the layer checks (internal/layers) and scripts/select-tests.sh --run pass.
