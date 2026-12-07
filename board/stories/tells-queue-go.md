---
kind: code
status: blocked
epic: port-tell
port: true
depends_on: [readers-exit, port-agent-starts]
needs: the epics this one waits on (readers-exit, port-agent-starts): this epic is planned ahead of them, so every story waits until they land
touches: [internal/tellqueue/queue.go, internal/tellqueue/queue_test.go, scripts/test-map.tsv:internal/tellqueue row]
estimate_lines: 290
easy: false
---

# Go that nothing runs: queueing a tell for a busy agent, and which of two tells of a kind is the newer

Needs nothing from this epic or another: tells-files-go's names, Lock and CheckLive come in as funcs in its Deps, under the names tells-files-go gives them, and tell-wire fills them, so the two build at once. New rules package internal/tellqueue. Queue is tell_queue (agents.sh:2389-2405): the entry goes to a temp file before the lock and is renamed under it. Under the lock, a tell older than one sent, queued or on its way since (NewerSent) goes nowhere, with the replaced: line; the kind's .sending.* and .tries are removed; then Later. It ends with `queued: <name> (busy); ...`. The [queued] form writes nothing. Its three die texts stay. Unqueue (:2423) gives 0, 1, 2 or 3, writes the born in .sent and makes .direct.<pid>. Inflight (:2444): a claimed token's pid, or a direct mark's, alive; a dead .direct is removed and a dead .claimed is left. NewerSent is :2459. Claim (:2479) gives 0, 1 or 3 and updates .sent unless a newer born is there. Later is tell_queue_later (:2502): no start while CheckLive holds, .listfail removed, a token `<pid>.<random>`, and .later written as `<epoch> <tok> -`, then again with the pid; the start is a func. The tell_outcome and tell_replaced texts (:2407,2411) stay word for word. Each case's result is recorded from the bash.

**Done when:**
- (1) Go tests through fakes: two tells of a kind read in either order leave the newer; a direct tell while one is claimed queues behind it; a dead direct mark is removed and a dead claimed one kept; Claim gives 3 with a live tell on its way; Later starts nothing while a live check holds .later, and one after its pid dies; each die and outcome text. (2) Each goes red on a worktree copy without .git with its rule broken: NewerSent with <= in place of <, Unqueue writing no .sent, Inflight keeping a dead direct mark. The PR quotes the FAIL lines. (3) gofmt -l . prints nothing; go vet ./... and go test ./... (internal/layers included) pass; scripts/test-map.tsv maps internal/tellqueue.
