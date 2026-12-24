---
kind: code
status: blocked
epic: port-frame
port: true
depends_on: [lead-project-go, workspaces-go, runner-calls-go, loop-exit]
needs: lead-project-go: internal/leadsession.LeadProject. workspaces-go: iface.Workspaces and internal/workspaces' List and ProjectLabel. runner-calls-go: iface.Panes' TabRename.; the epics this one waits on (loop-exit): this epic is planned ahead of them, so every story waits until they land
touches: [internal/leadlabel/label.go, internal/leadlabel/label_test.go, cmd/swarm/lead_rename.go, cmd/swarm/lead_rename_test.go, bin/ported/_lead-rename, internal/iface/workspaces.go:WorkspaceRename, internal/adapter/herdr/workspaces.go:WorkspaceRename, internal/adapter/herdr/workspaces_test.go:rename case, bin/lib/lifecycle.sh:lead_rename, bin/lib/lifecycle.sh:lead_label, tests/diff_fixtures_lead_label.sh, tests/nopy_list.txt:lead_label_body line, docs/port/swarm-names.tsv:SWARM_LEAD_HERDR_WAIT row, docs/port/exit-codes.tsv:_lead-rename row, scripts/test-map.tsv:internal/leadlabel row]
estimate_lines: 290
easy: false
---

# The lead's workspace label is chosen and set in Go, and bash's lead_rename only guards and runs the binary

Needs lead-project-go (internal/leadsession.LeadProject), workspaces-go (iface.Workspaces, internal/workspaces List and ProjectLabel) and runner-calls-go (iface.Panes' TabRename). Rules package internal/leadlabel, rule for rule from lead_label (bin/lib/lifecycle.sh:247-296, its herdr list the binary's `_herdr-workspaces` under WORKSPACE_WAIT=LEAD_HERDR_WAIT, :228, bin/lib/build.sh:301): a label swarm.sh gave a conductor or its agents is kept; another project's lead's is kept, told by its directory; otherwise `swarm-lead · <project_label>` with other leads' labels counted as bash's awk counts them; a refused rename recorded as refused with its line; a refused tab rename noted; a call cut at its bound (142) records nothing; the record re-read and kept as bash keeps it, then written whole and renamed into place. New WorkspaceRename on iface.Workspaces and the herdr adapter. Each herdr call is bounded by LEAD_HERDR_WAIT (SWARM_LEAD_HERDR_WAIT, 5 s). Entry `_lead-rename` in cmd/swarm/lead_rename.go, with the frame and marker bin/ported/_lead-rename: lead_rename's own-project check through internal/leadsession in-process (SWARM_PROJECT empty, else the lead_caller form), then the label. bash lead_rename (:213-229) keeps only its no-process guards: HERDR_ENV, the workspace id, NESTED_CALL, the socket, stderr not /dev/null, and the record already holding the workspace. Then it runs `binary_run _lead-rename`. lead_label goes. tests/workspace_labels_test.sh and tests/swarms_test.sh already drive swarm.sh from outside. New tests/diff_fixtures_lead_label.sh: a fresh label, a kept conductor label, another lead's, a refused rename, a refused tab, a recorded workspace, each with a herdr stub; body fixture fx_lead_label_body runs `_lead-rename` directly with the fixture's frame.

**Done when:**
- (1) bin/lib/lifecycle.sh has no lead_label, and lead_rename runs the binary only past its guards. (2) tests/workspace_labels_test.sh and tests/swarms_test.sh pass unchanged; tests/diff_run.sh --base <base> HEAD is clean on tests/diff_fixtures_lead_label.sh; tests/nopy_list.txt has `lead_label_body python3 awk sed perl curl mktemp mv rm` and tests/nopy_test.sh passes. (3) On a worktree copy without .git, a fixture differs with a conductor's label taken, and a Go test goes red with a cut call recorded; the PR quotes the FAIL lines. (4) The speed job is within bounds; go test ./... passes.
