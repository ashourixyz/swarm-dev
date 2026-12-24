---
kind: code
status: blocked
epic: port-upgrade
port: true
depends_on: [readers-exit, port-step-up, port-conduct, port-review-agent, port-lead-wait, port-wait-pr]
needs: none; the epics this one waits on (readers-exit, port-step-up, port-conduct, port-review-agent, port-lead-wait, port-wait-pr): this epic is planned ahead of them, so every story waits until they land
touches: [internal/agentslog/newest.go, internal/agentslog/newest_test.go, internal/agentslog/testdata/newest.json, scripts/test-map.tsv:internal/agentslog row, internal/upgradeclosed/closed.go:newest and recorded]
estimate_lines: 150
easy: true
---

# Go that nothing runs yet: the newest agents.tsv record per agent, in internal/agentslog

Needs nothing. At plan time no story read agents.tsv as a list of records (the Re-read note says what main has now): sessions-go's SessionID and builder-model-go read one name's last line only, and agent-field-go reads pane records, not agents.tsv. So this epic adds the one reader, and upg-list-go, upg-closed-go and upg-fresh-go take its answers as a func in their Deps, which upg-wire fills, so all four build side by side. New rules package internal/agentslog, rule for rule from the awk in upgrade_list, upgrade_story and upgrade_label_conductor (bin/lib/lifecycle.sh). Newest: over agents.tsv's text, only lines with exactly 7 tab fields; per name (field 3), the role (field 2) and kind (field 4) of its newest such line; names in the order each was first seen. The newest record is chosen first and the kind is read from it: a name whose last line is codex is codex, whatever its earlier lines say. Has: whether a name has any 7-field line. A missing or unreadable file is no records, as the awk's 2>/dev/null gives. Cases recorded from the awk into internal/agentslog/testdata/newest.json, so they outlive it.

Re-read (2026-12-24, reread-port-upgrade, main bd09e38f8): one reader is on main now. internal/upgradeclosed (#1724) reads agents.tsv's 7-field lines itself, for the closed check: tsvLines, newest and recorded (internal/upgradeclosed/closed.go:360-395) are Newest and Has for one name. So internal/agentslog becomes the one copy (P3) and upgradeclosed's newest and recorded call it, its closed_test.go cases passing unchanged. The awk this ports is upgrade_list's (bin/lib/lifecycle.sh:2138-2139) and upgrade_story's role read (:2324); upgrade_label_conductor's is gone into that Go.

**Done when:**
- (1) Go tests over the recorded cases, each equal to the awk's: claude then codex for one name gives codex; codex then claude gives claude; a name seen first, then others, then itself again keeps its first place; a 6-field and an 8-field line are skipped; an empty file gives none. (2) On a worktree copy without .git, the claude-then-codex case goes red with the kind taken from the first line, and the order case with names sorted; the PR quotes the FAIL lines. (3) go test ./internal/layers/ passes.
- internal/upgradeclosed reads agents.tsv only through internal/agentslog, and its tests pass unchanged; a grep for a 7-field agents.tsv split in internal/upgradeclosed finds none; the PR quotes it.
