---
kind: code
status: blocked
epic: port-close
risk: high
port: true
depends_on: [close-agent-go, close-keep-go, close-panes-go, close-arms, close-frame-fields, bridge-starts, tell-arms, watch-arms, require-checks-go, state-writer-switch, readers-exit, port-agent-starts]
needs: close-agent-go, close-keep-go: internal/closeagent and its Panes and Builds contracts; close-panes-go: the exit constants; close-arms: the arms; close-frame-fields: the frame's fields; bridge-starts: the extra-variables form; tell-arms: `_record-incident` and `_api-stopped`; watch-arms: `_ladder-step`; require-checks-go: herdr's checks; state-writer-switch: Set and state_lock; the epics this one waits on (readers-exit, port-agent-starts): this epic is planned ahead of them, so every story waits until they land
touches: [cmd/swarm/close.go, cmd/swarm/close_test.go, scripts/test-map.tsv:cmd/swarm/close.go row]
estimate_lines: 280
easy: false
---

# The binary's close, _close-agent and _close-cause forms, not yet registered

Needs internal/closeagent (close-agent-go, close-keep-go) with its Panes and Builds contracts, closepanes' exit constants (close-panes-go), close-arms' arms and the frame's fields (close-frame-fields). From other epics: bridge-starts' extra-variables form, so a bridged die becomes the Go run's die-file line; tell-arms' `_record-incident` and `_api-stopped`; watch-arms' `_ladder-step`; require-checks-go's herdr checks; state-writer-switch's Set and state lock; and port-lead-queue-prs' Go heads_green, whose slug the lead names before this story is written (contradictions). risk high: it wires the steps that close PRs, delete branches on origin and remove worktrees. cmd/swarm/close.go fills closeagent's Keep and Busy deps and Close's own, the arms through bridge() on a call whose stdout is a buffer (cmd/swarm/bridge.go:31-40). runClose(f, args, panes func(all bool) (closeagent.Panes, error), builds closeagent.Builds) is `close <name> [cause] [--drop] [--all]`: require_herdr's checks; --all stripped first, then --drop, so `close x --all --drop` dies as bin/swarm.sh:844 does; one panes(all) call per close, so Busy and Shut share one Lists read; Close; then the `no pane was closed for <name>` die when refused (:847). runCloseAgent (`_close-agent <name> [cause]`, for merged_build) takes the same two parameters and exits 0 closed, 3 kept and 4 refused, closepanes' constants. runCloseCause (`_close-cause <word>`) exits 0 for a cause IsCause takes and 1 otherwise, for main's arm. It registers no entry (cmd/swarm/frame_test.go:142-163): close-switch registers each beside its marker and passes close-panes-wire's newClosePanes and close-clear-wire's newCloseBuilds. Tests pass fakes for the two parameters. Board state is written under state_lock as state-writer-switch takes it (P4); close takes no lock of its own.

**Done when:**
- (1) cmd/swarm tests with herdr and gh stubs, a stub swarm.sh and fakes for panes and builds: `close x --all --drop` dies with bash's line; an unknown cause; a kept build; a counted and cleared build; --drop's dropped: lines; `close conduct-x --all` calling panes with all true; a conductor close calling panes once; a refused cut name's die and exit; the ladder's PARTWAY and BUSY dies; runCloseAgent exiting 3 on a kept pane and 0 on a closed one; the idle-no-pr incident for a 33-character name passing the slug to `_record-incident`; runCloseCause 0 for met and 1 for done. (2) On a worktree copy without .git, each goes red: `close x --all --drop` accepted; all not passed to panes; runCloseAgent exiting 0 on a kept pane; the refused die skipped. The PR quotes the FAIL lines. (3) go test ./... and go test ./internal/layers/ pass; gofmt -l . prints nothing.
