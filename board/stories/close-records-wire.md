---
kind: code
status: blocked
epic: port-close
port: true
depends_on: [close-fields-go, close-records-go, close-archive-go, close-frame-fields, readers-exit, port-agent-starts]
needs: close-fields-go: PaneClosed, Fields and Cut; close-records-go: HasRecords and LabelRecord; close-archive-go: Archive; close-frame-fields: the frame's fields; the epics this one waits on (readers-exit, port-agent-starts): this epic is planned ahead of them, so every story waits until they land
touches: [cmd/swarm/close_records.go, cmd/swarm/close_records_test.go, scripts/test-map.tsv:cmd/swarm/close_records.go row]
estimate_lines: 200
easy: false
---

# The binary's _pane-closed, _agent-fields, _archive, _has-records and _label-record forms, not yet registered

Needs close-fields-go's PaneClosed, Fields and Cut, close-records-go's HasRecords and LabelRecord, close-archive-go's Archive and close-frame-fields' fields. cmd/swarm/close_records.go: run functions for the forms bash keeps calling once close-switch deletes their bodies, each printing and exiting as its bash does: runPaneClosed (`_pane-closed <pane> <name> [recorded] [slug]`, appending the line through internal/events' Appender), runAgentFields (`_agent-fields <name> [slug]`), runArchive (`_archive <name>`, exit 0 whatever happens, as archive_session returns 0), runHasRecords (`_has-records <label>`, exit 0 or 1) and runLabelRecord (`_label-record <record> <label>`, exit 0 or 1). It registers no entry (cmd/swarm/frame_test.go:142-163); close-switch registers them beside their markers. Tests call the run functions directly.

**Done when:**
- (1) cmd/swarm tests: a pane-closed line with slug= and role= and one for a retired record; agent_fields' line for a builder and for a 33-character name with its slug; an archive made, one skipped, and one whose write fails still exiting 0; has-records and label-record true and false, ce-foo's record not ce's. (2) On a worktree copy without .git, runArchive's failure exit passed through, and a prefix match in runLabelRecord, each go red; the PR quotes the FAIL lines. (3) go test ./... and go test ./internal/layers/ pass; gofmt -l . prints nothing.
