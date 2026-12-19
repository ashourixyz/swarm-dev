---
kind: code
status: blocked
epic: port-close
port: true
depends_on: [readers-exit, port-agent-starts]
needs: the epics this one waits on (readers-exit, port-agent-starts): this epic is planned ahead of them, so every story waits until they land
touches: [internal/closepanes/panes.go, internal/closepanes/panes_test.go, scripts/test-map.tsv:internal/closepanes row]
estimate_lines: 300
easy: false
---

# Go that nothing runs yet: close_panes, close_pane and shut_agent

Needs nothing from this epic or another at build time. close-records-go's writers, TabIDs, HasRecords and LabelRecord, close-tabs-go's CloseTabs, close-fields-go's PaneClosed and Cut, and close-archive-go's Archive come in as plain func fields of PanesDeps, so all build at once; close-panes-wire fills them. Rules in internal/closepanes, which is on main with gone.go (https://github.com/ashourixyz/swarm-dev/pull/1656), whose comment is the package's, so no doc.go is added. Rule for rule from bin/lib/lifecycle.sh: ClosePanes (close_panes: the pane line under exactly the name; a conductor's epic by CloseEpic; the refusal under a long name's cut, with its text; the own pane; both dies), CloseEpic (close_epic's three outcomes, with its stderr line for two names), CutLive, OwnPane, ClosePane (close_pane: the record found when not given; the record's tab closed when the pane is its last, unless alone; the kept line when its tabs cannot be listed; the pane kept when herdr cannot close it; no record found) and Shut (shut_agent: ClosePanes with all passed on to CloseTabs, then the archive and .swarm/zdotdir/<name> removed, unless the pane is kept). CLOSE_PANE_KEPT and CLOSE_REFUSED become an Outcome the caller reads, never globals. The exit codes the entries and bash wrappers share are constants here, one copy: ExitClosed 0, ExitNoRecord 1 (close_pane's return 1, which build.sh:1581 reads), ExitKept 3, ExitRefused 4, ExitDieKept 5. Names are cut and matched through the Cut func. Pane close through a PaneClose func (runner-calls-go's Panes). panes.go names its types with no prefix the sibling files use (PanesDeps, Outcome).

Re-read (2026-12-18, reread-port-close, main 158a6edc): close_pane now closes through the binary's `_pane-gone` (bin/lib/lifecycle.sh:2094-2124, internal/closepanes' PaneGone): a pane herdr no longer has counts as closed, with its record dropped and its own line, `closed pane <name>: herdr had no pane <pane> any more, so only its record went`. ClosePane calls PaneGone in process. Done when (1) gains: a pane herdr has no longer.

**Done when:**
- (1) go test ./internal/closepanes/ passes with cases from the bash's recorded outputs: a builder's pane, a tab's last pane closing its tab, alone, a conductor with its epic's tabs, all passed to CloseTabs, a backlog conductor, a long name refused under its cut, a conductor not found with no herdr list (die), a pane herdr cannot close (kept), a pane no record holds (ExitNoRecord), and a kept pane skipping the archive. (2) On a worktree copy without .git, the cut refusal removed, all dropped before CloseTabs, and the archive run while the pane is kept, each go red; the PR quotes the FAIL lines. (3) gofmt, go vet and go test ./internal/layers/ pass.
