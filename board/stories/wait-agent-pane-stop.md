---
kind: code
status: blocked
epic: port-wait-agent
port: true
depends_on: [panes-screen-go, workspaces-go, readers-exit]
needs: panes-screen-go: internal/screen's turnLines, boxBorders and API_STOP, which this builds on. workspaces-go: PathHash's POSIX cksum.; the epics this one waits on (readers-exit): this epic is planned ahead of them, so every story waits until they land
touches: [internal/screen/stop.go, internal/screen/stop_test.go, internal/screen/testdata/stop/, internal/workspaces/workspaces.go:cksum export]
estimate_lines: 200
easy: false
---

# Go that nothing runs yet: pane_stop and stop_id on internal/screen's turn lines

Uses panes-screen-go's internal/screen: its turn_lines and box_borders rule and its API_STOP pattern (panes.py:385-421), which already port the part of pane_stop that picks the lines read, so this file reuses them and writes no second copy. Uses workspaces-go's POSIX cksum (PathHash's), exported from internal/workspaces if it is not, so there is no second CRC table. Go only; no bash changes (wait-agent-pane-wire switches it). internal/screen/stop.go, rule for rule (bin/lib/agents.sh pane_stop, stop_id, pane_sum): Stop (over turnLines: API Error with or without (<model>) after ⏺ or ● at the margin; model-error for a 400 or 404 naming the model; the auto-mode denial under ⎿; a submitted prompt `> ` or `❯ `; the line printed with its marker cut, as pane_stop's tab line), StopID (`<turn>/<line>` from cksum of the turn's lines and of the line, `-` with no prompt) and Sum (pane_sum's cksum, `<crc> <len>`). Every pattern a literal. The bash's outputs are recorded as testdata, so the tests outlive the awk.

**Done when:**
- (1) Go tests from the bash's recorded outputs over tests/fixtures/panes and new screens: an API Error with a model, a 404 model_not_found (model-error), a 500 (api-error), an auto-mode denial, a tool result quoting each, an agent's indented API Error:, a stop under a later prompt, a half-typed box, a banner box higher up, and StopID with and without a prompt. (2) On a worktree copy without .git, a Go test goes red with the box's upper border taken as the lower, with model-error given for a 500, with the denial read from an agent's own text, and with turnLines' reply-below-the-border rule dropped (StuckKind's tests go red too, showing one copy); the PR quotes the FAIL lines. (3) gofmt, go vet, go test ./... and the layer checks pass.
