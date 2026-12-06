---
kind: code
status: blocked
epic: port-tell
port: true
depends_on: [readers-exit, port-agent-starts]
needs: the epics this one waits on (readers-exit, port-agent-starts): this epic is planned ahead of them, so every story waits until they land
touches: [internal/tellcheck/check.go, internal/tellcheck/check_test.go, scripts/test-map.tsv:internal/tellcheck row]
estimate_lines: 280
easy: false
---

# Go that nothing runs: the queued-tell check's looks, its delivery and its stamps

Needs nothing from this epic or another: tells-files-go's names, Lock, Queued, CheckLive, Count, State and PaneClear, and tells-handoff-go's Take, Requeue, Unsend, Drop, Handoff and Undelivered come in as funcs in its Deps, filled by check-wire, so all build at once. New rules package internal/tellcheck. Check is tell_queue_check (agents.sh:2526): it looks every NOTE_WAKE_SECS, unscaled as `sleep` is there, while Look holds, and on the way out removes .later while it holds the token. Look (:2538): a plugin root with no swarm.sh stops it; a held lock skips the stamp, not the look; the stamp is `<epoch> <tok> <pid>`. Stamp (:2553). Pass (:2622): any .sending.* is put back first. No agent list adds to .listfail, and TELL_LIST_TRIES in a row hand everything on. A tell for another pane, or every tell once the session is gone, is dropped with its why. Idle, or waiting or blocked over a clear pane, sends the oldest. Send (:2688): Take to .sending.<tok>, then the child tell through a func, with SWARM_TELL_QUEUED set to `<pane> <from> <tok>`, stamped every NOTE_WAKE_SECS while it runs. Then it acts on what is left. An unclaimed tell goes back while under TELL_QUEUE_TRIES failed tries, and is handed on with the child's last `swarm: ` line after that. A claimed one is done on exit 0 and goes back on the two busy texts. It is done on the stepped-up, held and partway texts, and handed on otherwise. .tries is cleared unless the tell went back. Every text is word for word.

**Done when:**
- (1) Go tests through fakes, from tests/tell_queue_test.sh's cases: a delivery that finds the agent busy again is put back and goes on the next look; three failed deliveries hand it on with the child's line; five looks with no list hand everything on, and a list in between starts the count again; a tell for a moved pane is dropped, never sent; the stamp keeps the check live through a delivery longer than TELL_CHECK_DEAD_SECS; a step-up's texts end it with nothing handed on. (2) Each goes red on a worktree copy without .git with its rule broken: the try limit off by one, .listfail kept across a good list, a moved pane's tell sent. The PR quotes the FAIL lines. (3) gofmt -l . prints nothing; go vet ./... and go test ./... (internal/layers included) pass; scripts/test-map.tsv maps internal/tellcheck.
