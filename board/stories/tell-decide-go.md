---
kind: code
status: blocked
epic: port-tell
port: true
depends_on: [agent-field-go, free-name-go, readers-exit, port-agent-starts]
needs: agent-field-go: agentnames.Field. free-name-go: waiting_for's Go.; the epics this one waits on (readers-exit, port-agent-starts): this epic is planned ahead of them, so every story waits until they land
touches: [internal/tell/tell.go, internal/tell/tell_test.go, internal/tell/gone.go, internal/tell/gone_test.go, scripts/test-map.tsv:internal/tell row]
estimate_lines: 300
easy: false
---

# Go that nothing runs: what tell decides before it sends

Needs agent-field-go's Field and free-name-go's waiting_for in Go; report.AgentName is on main. These come in as funcs in its Deps, filled by tell-wire, so they build at once: tells-files-go's State, PaneClear and Direct; tells-queue-go's Queue, Unqueue, Claim and Later; tell-findings-go's gates and goal; tell-deliver-go's Deliver; note-path-go's note path; and red-scan-switch's ReviewPane. New rules package internal/tell, from tell_agent (agents.sh:1708-1817), tell_gone (:1646) and tell_from (:2289). The kind check and its text. A note only to a live `conduct-<epic>`, not -done. herdr's list read once through AgentRunner.Agents (internal/iface/iface.go:33) at the bound Deps gives (the caller's, else TELL_LIST_WAIT, 30 s), with at least one agent in it, or `herdr could not list its agents; tell it again`. The pane is this project's, or the agent is `not one this project started`. Gone: the role from the name's agents.tsv line, else from its name; the where texts; state=gone with a pane, state=none without. A queued delivery goes only to its own pane. born is read in nanoseconds before the state read. State's word picks the branch: queued, except a resume to an agent whose pane shows its turn ended on a network error while the network answers (outage_stopped, agents.sh:688, :1754-1757), which goes now; waiting or blocked over PaneClear's clause; gone; unknown; herdr:unknown; or any other status. Each refusal keeps its state= field. Unqueue's four codes; the .direct.<pid> mark is removed when the tell ends. Claim's codes, with their queued: and replaced: outcomes. From is review when the pane running it is review-<slug>'s by ReviewPane, else the conductor, and the conductor too with no HERDR_PANE_ID or no list. The header is `From the conductor:` or `From the review agent:`, then a blank line and the file. DELIVER_LINE is the file's first non-empty line. It ends with `told <name>`. SWARM_TELL_QUEUED is read once and kept from every start the tell makes. Every text is word for word.

**Done when:**
- (1) Go tests through fakes, from the refusal cases of tests/tell_blocked_test.sh and tests/tell_queue_test.sh: each state's outcome and state= field; a queued delivery to a moved pane refused; of two direct tells of a kind, the older replaced; a review pane's tell headed `From the review agent:`, and a pane named review-x whose role is a builder's headed `From the conductor:`; the list read at the bound Deps gives. (2) Each goes red on a worktree copy without .git with its rule broken: no state= on herdr:blocked, another project's agent told, From ignoring the role. The PR quotes the FAIL lines. (3) gofmt -l . prints nothing; go vet ./... and go test ./... (internal/layers included) pass; scripts/test-map.tsv maps internal/tell.
