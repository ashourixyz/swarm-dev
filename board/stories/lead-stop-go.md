---
kind: code
status: blocked
epic: v041-fixes-speed
port: true
depends_on: [hook-input-go, hook-stop-cache-go, hook-stop-verdict-go, hook-stop-started-go, panes-herdr-listed, agent-name-cut-go, ]
needs: hook-input-go: stop_hook_active and cwd. hook-stop-cache-go: Fresh and Keep. hook-stop-verdict-go: the deadline, Block and the verdict line. hook-stop-started-go: Started, BoardNewer and Name. panes-herdr-listed: Listed, the live walk's predicate. agent-name-cut-go: agentnames.Cut, which Name takes.; the epics this one waits on (): this epic is planned ahead of them, so every story waits until they land
touches: [cmd/swarm/lead_stop.go, cmd/swarm/lead_stop_test.go, bin/ported/_lead-stop, scripts/test-map.tsv:cmd/swarm/lead_stop row]
estimate_lines: 290
easy: false
---

# Go that nothing runs yet: the whole lead-stop decision as one `_lead-stop` entry, its step, its started check and its verdict

Needs hook-input-go: stop_hook_active and cwd. Needs hook-stop-cache-go: Fresh and Keep. Needs hook-stop-verdict-go: the deadline, Block and the verdict line. Needs hook-stop-started-go: Started, BoardNewer and Name. Needs panes-herdr-listed: Listed, for the live walk. Needs agent-name-cut-go: agentnames.Cut, which Name takes. lead-stop.sh starts python3 for its input, perl, mktemp and date to keep the step, python3 for the live walk and the critic check, and python3 again for the block. Entry `_lead-stop` in cmd/swarm/lead_stop.go (the entry hook-stop-switch names, which later builds on this one); marker bin/ported/_lead-stop. It does what the hook does, in order. Read the hook's JSON on stdin; stop_hook_active allows at once. Read the lead_stop setting; off allows with no line. Take the kept step when Fresh (BoardNewer over the board through the store); else run `swarm.sh _step` through the bridge under the deadline and Keep its first line. Then Started, with its lookups as functions called only in the branch that needs them: the board folder through the store; git's show-ref, symbolic-ref and rev-list through the repo adapter, each under the deadline; herdr's agent list through the herdr adapter under the deadline, with Listed as the predicate. Then log the verdict line and, for blocked, print Block's JSON. Any lookup that fails allows the stop, as the hook does. It reads only what the step's branch needs: collect and hld call no lookup, and a drafted plan calls no herdr. No caller: lead-stop-switch wires it. The hook's binary run reaches the binary directly, not through swarm.sh, so the entry logs only its own lead-stop line. cmd/swarm gains files from many stories of this epic at once: name every helper after its file, so two siblings never redeclare a name in the merge queue.

**Done when:**
- (1) go test ./cmd/swarm/ passes with cases over a fixture project: stop_hook_active (allowed, no _step run); lead_stop off (nothing logged); a Fresh kept step (no _step run: the bridge stub logs no call); a stale one (_step run once and kept); a _step past the deadline (allowed); each step kind started and not, with the lookups' stubs logging which ran (collect and hld none; a drafted plan no herdr); a herdr list that fails (allowed). (2) The blocked case prints the same JSON lead-stop.sh prints today, byte for byte, and logs one lead-stop line; allowed prints nothing and logs one. (3) go test -v ./internal/layers/ passes. Each case fails when its part is removed, proved on a worktree copy without .git (AGENTS.md).
