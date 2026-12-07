---
kind: code
status: blocked
epic: port-frame
risk: high
port: true
depends_on: [lead-label-go, gh-env-go, lead-project-go, hook-session-dir-drop, hook-stop-switch, hook-reminder-switch, loop-exit]
needs: lead-label-go: internal/leadlabel and `_lead-rename`'s work. gh-env-go: the gh env set in Go. lead-project-go: internal/leadsession. hook-session-dir-drop: session_dir gone. hook-stop-switch, hook-reminder-switch: the two hooks no longer source the file.; the epics this one waits on (loop-exit): this epic is planned ahead of them, so every story waits until they land
touches: [cmd/swarm/main.go:lead label before the entry, cmd/swarm/main_test.go:lead label cases, cmd/swarm/lead_rename.go, bin/ported/_lead-rename, bin/swarm.sh:dispatch lead_rename call, bin/swarm.sh:NESTED_CALL, bin/lib/lifecycle.sh:lead-session source, bin/lib/lifecycle.sh:lead_caller, bin/lib/lifecycle.sh:lead_rename, hooks/lead-session.sh, tests/diff_fixtures_lead_label.sh:body fixture, docs/port/exit-codes.tsv:_lead-rename row, docs/running.md:Workspace labels]
estimate_lines: 220
easy: false
---

# The binary labels the lead's workspace itself, and hooks/lead-session.sh goes

Needs lead-label-go (internal/leadlabel and `_lead-rename`'s work) and gh-env-go (bash no longer exports SWARM_GH_VIA, so the binary sees only an inherited one). From other epics: lead-project-go (internal/leadsession, and the hook file's lead_project wrapper), hook-session-dir-drop (session_dir gone from hooks/lead-session.sh), hook-stop-switch and hook-reminder-switch (hooks/lead-stop.sh and hooks/user-caught-reminder.sh no longer source it). In cmd/swarm/main.go, before every entry whose name does not start with `_` (dispatch's rule, bin/swarm.sh:841): lead_rename's guards in-process (HERDR_ENV, the workspace id, nested meaning an inherited SWARM_GH_VIA read before gh-env sets it, the socket, stderr not /dev/null, the record already holding the workspace), then the own-project check and the label. Delete dispatch's lead_rename call, lead_rename, lead_caller, NESTED_CALL, lifecycle.sh's source of hooks/lead-session.sh, hooks/lead-session.sh, and `_lead-rename` with its marker and exit-codes row. On the base, show that no file but lifecycle.sh sources hooks/lead-session.sh, and name the line that was last. hooks/ is a protected path, so the user merges it.

**Done when:**
- (1) hooks/lead-session.sh, lead_rename, lead_caller, NESTED_CALL and `_lead-rename` are gone, and no file names hooks/lead-session.sh but the docs this corrects. (2) tests/workspace_labels_test.sh, tests/swarms_test.sh and the hooks' tests pass; tests/diff_run.sh --base <base> HEAD is clean on tests/diff_fixtures_lead_label.sh (its body fixture now runs a command, not `_lead-rename`). (3) On a worktree copy without .git, workspace_labels_test.sh goes red with SWARM_GH_VIA read after gh-env sets it (every run nested, none labelled), and with the guard skipping a non-nested run; the PR quotes the FAIL lines. (4) go test ./..., shellcheck and scripts/select-tests.sh --run pass; the PR body has a `Docs:` line for each doc it corrects.
