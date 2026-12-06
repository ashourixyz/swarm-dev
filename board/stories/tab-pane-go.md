---
kind: code
status: blocked
epic: port-story
port: true
depends_on: [workspaces-go, agent-field-go, frame-start-fields, start-caller-fixtures, readers-exit, port-agent-starts]
needs: workspaces-go: Workspaces.PaneList. agent-field-go: the pane-record reader OwnPanes uses. frame-start-fields: STATE_DIR. start-caller-fixtures: the story and review-agent fixtures.; the epics this one waits on (readers-exit, port-agent-starts): this epic is planned ahead of them, so every story waits until they land
touches: [internal/startretry/tabpane.go, internal/startretry/tabpane_test.go, cmd/swarm/tab_pane.go, bin/ported/_tab-pane, bin/lib/build.sh:tab_pane, tests/diff_fixtures_tab_pane.sh, tests/nopy_list.txt:tab_pane_body line]
estimate_lines: 170
easy: false
---

# tab_pane runs in Go

No deps in this epic. Uses workspaces-go's PaneList, agent-field-go's pane-record reader and frame-start-fields' STATE_DIR. tab_pane (bin/lib/build.sh:1289-1297) sits in port-review-agent's range, but build_story's retry needs it first. Rules package internal/startretry: TabPane, the last pane a tab's records (<tab> and <tab>-<n>, read through iface.Store) hold under a name herdr still lists, with one bounded pane list and no python3 or awk; nothing when herdr cannot list. Entry `_tab-pane <tab> <pane-name>`; bash tab_pane becomes one binary_run line for build_story and review_start_failed.

**Done when:**
- (1) tab_pane is one binary_run line. (2) Go tests from the bash's recorded answers: a tab with <tab>-<n> records, a dead pane, two records with the name, herdr failing. On a worktree copy without .git they go red with a dead pane returned and with the first record kept over the last; quoted. (3) tests/review_agent_test.sh and step_up_slow_start_test.sh pass, and tests/diff_run.sh --base <base> <head> is clean on start-caller-fixtures' story and review-agent fixtures and on a new fx_tab_pane_body, which runs the binary directly with the fixture's frame. (4) tests/nopy_list.txt has `tab_pane_body python3 awk`; tests/nopy_test.sh, go test ./..., the layer checks and scripts/select-tests.sh --run pass.
