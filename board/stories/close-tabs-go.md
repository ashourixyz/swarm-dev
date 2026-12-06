---
kind: code
status: blocked
epic: port-close
risk: high
port: true
depends_on: [agent-state-go-check, sessions-go, base-port, readers-exit, port-agent-starts]
needs: agent-state-go-check: the agent_status allowlist this adds HerdrStatus to; sessions-go: SessionState; base-port: RepoDir; the epics this one waits on (readers-exit, port-agent-starts): this epic is planned ahead of them, so every story waits until they land
touches: [internal/closepanes/tabs.go, internal/closepanes/tabs_test.go, internal/layers/agentstatus_test.go:allowed functions]
estimate_lines: 300
easy: false
---

# Go that nothing runs yet: close's lists, live_agents and the tab closers

Needs agent-state-go-check's allowlist in internal/layers/agentstatus_test.go, which this adds one function to, sessions-go's SessionState and base-port's RepoDir. close-records-go's writers and TabIDs, close-fields-go's PaneClosed and close-archive-go's Archive come in as plain func fields of TabsDeps, so all build at once. risk high: LiveAgents decides whether a working agent's tab is closed. internal/closepanes/tabs.go, rule for rule from bin/lib/lifecycle.sh: Lists (close_lists: herdr's panes as pane and tab, its agents as pane, status and name with an OK flag, Claude Code's list, the records and agents.tsv's started names, read once per close; a value the caller holds, so Busy and Shut share one read as CLOSE_KEEP_READ does, lifecycle.sh:587); Session(name) and Herdr(name) on Lists, the state conductor_busy reads; HerdrStatus (an agent's status out of a herdr agent list, the one function added to the allowlist; Busy and the idle waiter get it as a func from their wiring); CloseTabs (close_tabs: every tab listed before any is kept or closed; kept_unlisted's line); CloseTab (close_tab: live agents kept unless all, each kept agent's line and record_kept; each agent's session archived; tabs closed; pane-closed lines; the record removed); LiveAgents (live_agents: every keep reason in its order, the pane running the command, starting, cut names); OpenHeads (close_heads: gh pr list --state open --limit 1000 headRefName, once per repo, failing 1 with no origin and 2 when gh cannot tell) through iface.CodeHost.Run under context.WithTimeout made in the function; CutNames (close_stories). Tab close through a TabClose func (runner-calls-go's Panes). Types and test doubles carry a tabs prefix (TabsDeps, tabsFake).

**Done when:**
- (1) go test ./internal/closepanes/ passes with cases from the bash's recorded outputs: a tab kept for each live reason (this command's pane, working, waiting, state unknown, no list, starting, PR open, gh failing, story not found), --all closing it, a tab whose ids cannot be listed, a herdr tab close that fails keeping its record, gh's two failures, and one Lists read serving Session, Herdr and CloseTabs. (2) On a worktree copy without .git, a waiting agent read as idle, and the record removed after a failed tab close, each go red; the PR quotes the FAIL lines. (3) go test ./internal/layers/ passes, and fails with the status read moved out of HerdrStatus.
