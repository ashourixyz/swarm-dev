---
kind: code
status: blocked
epic: port-close
port: true
depends_on: [tidy-panes-binary, workspaces-go, base-port, readers-exit, port-agent-starts]
needs: tidy-panes-binary: tidyPanes; workspaces-go: PaneList; base-port: internal/base; the epics this one waits on (readers-exit, port-agent-starts): this epic is planned ahead of them, so every story waits until they land
touches: [internal/tidy/doc.go, internal/tidy/tidy.go, internal/tidy/tidy_test.go, scripts/test-map.tsv:internal/tidy row]
estimate_lines: 280
easy: false
---

# Go that nothing runs yet: tidy's pane loop and tidy_worktrees

Needs tidy-panes-binary's tidyPanes for the closable list (cmd/swarm/tidy_panes.go, on main), workspaces-go's PaneList and base-port's internal/base for the base branch. OpenHeads and PaneClosed (close-tabs-go, close-fields-go) and the disk size (close-disk-go) come in as plain func fields, so all build at once. New rules package internal/tidy, with doc.go. Panes is tidy_panes' loop (lifecycle.sh:2329-2368): the --yes refusal with no HERDR_PANE_ID, each listed line, each close, the record's lines for the pane dropped (`$1 != p`, not record_drop's rule), pane-closed and `closed <n>`. Worktrees is tidy_worktrees (:2389-2465): git worktree list --porcelain read in Go; every keep reason in its order; the pane list read once, with its cwd; the open PRs read once; status, merge-base --is-ancestor and the base fetched once; remove with no --force, prune, and `removed <n> of <m> worktrees, freed <size>`. KBSize is kb_size. tidy.go declares Closers {OpenHeads; PaneClosed}, the contract close-panes-wire builds to. git through iface.Repo.Run with each call's Bound, bash's where it has one.

Re-read note (lead-loop, https://github.com/ashourixyz/swarm-dev/pull/2056): tidy-watcher-close gives tidyPanes a session-log read (bgtasks.Between) and a runner, so an agent with a live task that is not a swarm.sh wait is kept.

Re-read (2026-12-18, reread-port-close, main 158a6edc): tidy_panes now takes its list from the binary's `_tidy-panes`, with herdr's two lists on stdin split by a NUL. A line with a fifth field, keep, is a pane tidy keeps, and it prints that pane's `keep <name> (<reason>)` line after the close lines; a done; reason prints as `close <name> (<reason>)`. Panes ports that order and those lines. tidy_worktrees gained a keep reason, `its board PR is not opened yet`, for a board/* branch with no origin ref (:2389-2465, from tidy-keeps-new-board). Done when (1) gains both: a kept pane's line, and a board worktree never pushed.

**Done when:**
- (1) go test ./internal/tidy/ passes with cases from the bash's recorded outputs: each keep reason, a detached HEAD, a folder removed by hand, a remove git refuses, kb_size at 1023 KB, 1 MB and 1.5 GB, and tidy's list and --yes lines. (2) On a worktree copy without .git, two reasons swapped, kb_size's MB step moved, and the pane's line kept in its record, each go red; the PR quotes the FAIL lines. (3) gofmt, go vet and go test ./internal/layers/ pass.
