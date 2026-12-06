---
kind: code
status: blocked
epic: port-close
port: true
depends_on: [panes-records-go, agent-field-go, lead-session-go, readers-exit, port-agent-starts]
needs: panes-records-go: internal/panes and its record reader; agent-field-go: the exported PANE_RECORD reader; lead-session-go: the same test-map rows; the epics this one waits on (readers-exit, port-agent-starts): this epic is planned ahead of them, so every story waits until they land
touches: [internal/panes/write.go, internal/panes/write_test.go, internal/iface/tabs.go, internal/adapter/herdr/tabs.go, internal/adapter/herdr/tabs_test.go, scripts/test-map.tsv:internal/panes write row]
estimate_lines: 270
easy: false
---

# Go that nothing runs yet: the tab-record writers and a herdr tab list

Needs panes-records-go's internal/panes and its record reader, agent-field-go's export of the one PANE_RECORD reader, and lead-session-go, which edits the same test-map rows; add no second parser. Rules in internal/panes/write.go, rule for rule from bin/lib/lifecycle.sh, through iface.Store: RecordHas (record_has), RecordDrop (record_drop: a temp file renamed over the record, removed once empty), RecordKept (record_kept: the line moved from any other record, and recorded only for this project's agent by agents.tsv), LabelRecord (label_record: <label> or <label>-<n>, never a longer label), HasRecords (has_records) and TabIDs (tab_ids: the workspace from the record's first pane, else HERDR_WORKSPACE_ID as given; the ids of that workspace's tabs with the record's label; an error when herdr cannot list). HasRecords and LabelRecord have bash callers outside close on main (next's idle line, board.sh:954; plan_lines, lifecycle.sh:3680), which close-switch points at the binary. The format stays the PANE_RECORD shape next_pane writes. New interface Tabs (TabList(workspace)) in internal/iface/tabs.go, on herdr.Runner in internal/adapter/herdr/tabs.go, under context.WithTimeout made in the function, with the runner's short fixed bound. AgentRunner is not edited. Testdata records the bash's outputs.

**Done when:**
- (1) go test ./internal/panes/ ./internal/adapter/herdr/ pass with cases from the bash's recorded outputs: the last line dropped removes the file; a kept pane moved from another record; a pane in no record whose agent has no agents.tsv line is not recorded; ce-foo's record is not ce's, and ce-2's is; has_records true for a numbered overflow only; tab ids read from another workspace's record; two tabs with one label; a failing tab list returns an error, not no ids. (2) On a worktree copy without .git, the label match loosened to a prefix, and an empty record kept, each go red; the PR quotes the FAIL lines. (3) gofmt -l . prints nothing; go vet ./... and go test ./internal/layers/ pass.
