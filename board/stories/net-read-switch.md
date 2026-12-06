---
kind: code
status: blocked
epic: port-merge-base
risk: high
port: true
depends_on: [net-read-go, adapter-group-kill, ci-gate-switch, merge-deps-context, config-port, readers-exit, port-wait-pr]
needs: net-read-go: NetRead and NetError, which the entries run. adapter-group-kill: the group kill on every bounded git and gh call this switch makes live. ci-gate-switch: bash's ci_gate as one binary_run line, the form ci_green's net_read runs. merge-deps-context: Deps.Context, so each try runs inside the read's deadline. config-port: the body-fixture pattern.; the epics this one waits on (readers-exit, port-wait-pr): this epic is planned ahead of them, so every story waits until they land
touches: [cmd/swarm/net_read.go, cmd/swarm/net_read_test.go, bin/ported/_net-read, bin/ported/_net-error, bin/lib/merge.sh:net_error, bin/lib/merge.sh:net_read, bin/lib/merge.sh:NET_ERRORS and NET_WAITS constants, bin/swarm.sh:_net-read read-only line, tests/events_test.sh:_net-read RO_EXPECTED line, tests/diff_fixtures_net_read.sh, tests/merge_rules_gates_test.sh:head_green network case, tests/nopy_list.txt:net_read_body line, docs/port/exit-codes.tsv:_net-read and _net-error rows, scripts/test-map.tsv:cmd/swarm/net_read row]
estimate_lines: 260
easy: false
---

# bash's net_read and net_error run the binary

Needs NetRead and NetError (net-read-go), the group kill (adapter-group-kill), bash's ci_gate as one binary_run line (ci-gate-switch), Deps.Context (merge-deps-context) and config-port's body-fixture pattern. Planned ahead of its dependency epics (2026-12-06): every story waits on readers-exit, port-wait-pr and the epics before them. risk high: merge's head check (ci_green, head_green) and dropped-lines' reads go through it. P2's port PR for net_error and net_read (bin/lib/merge.sh:163-202), which no other story ports; port-merge deletes the ci_green and head_green callers. Entries in cmd/swarm/net_read.go: `_net-error <text>` and `_net-read <seconds> <code> gh <args>...|ci_gate <args>...`, gh through CodeHost.Run and ci_gate through merge.CIGate in-process with ciGateDeps (cmd/swarm/cigate.go:26), so it keeps its unscaled sleep and signal handling. The ci_gate form takes only `-` for its seconds and refuses a number with the usage and exit 1, as only ci_green runs it, always with - (merge.sh:208). NetRead's Nap is the scaled nap, never Deps.Sleep. Each new entry joins READ_ONLY_COMMANDS and tests/events_test.sh's RO_EXPECTED on a line of its own (`READ_ONLY_COMMANDS+=" <names>"`), never lengthening the shared line, as _dropped-lines and _union-file are listed. bash net_error and net_read become one binary_run line each, so merge_gh, ci_green and head_green keep working (P3). NET_ERRORS and NET_WAITS go from bin/lib/merge.sh; NET_TRIES and NET_FAILED stay, as merge_pr reads them (merge.sh:1534,1676), until port-merge (contradictions). New tests/diff_fixtures_net_read.sh: `swarm.sh dropped-lines` with a gh stub that fails on the network once and then answers, one that fails every try, and one slower than SWARM_BASE_MOVED_WAIT, which prints `did not list ... within Ns` on both trees. New case in tests/merge_rules_gates_test.sh: head_green's GraphQL read fails on the network and merge falls back to ci_green. Body fixture net_read_body runs both entries. Its body fixture follows config-port's pattern: on a tree with no marker for the entry it runs nothing, and it drops the entry's output, so the differential run sees no difference and tests/nopy_test.sh sees its starts; the public-command fixtures are the parity proof. docs/port/exit-codes.tsv gains their rows. The PR body maps each deleted function to its Go (P6).

**Done when:**
- tests/diff_run.sh --base <base> HEAD is clean for tests/diff_fixtures_net_read.sh, and the merge fixtures are clean over ten runs head against head.
- The every-try fixture under SWARM_SLEEP_SCALE=0.01 finishes in under 4 s, and does not on a worktree copy whose Nap is Deps.Sleep; the PR quotes both times.
- cmd/swarm tests: `_net-read 5 3 ci_gate ...` exits 1 with the usage; a gh form cut by its deadline exits 142.
- tests/nopy_list.txt has `net_read_body python3 awk sed perl curl`; tests/nopy_test.sh passes, and fails on a worktree copy whose NetError starts sed; the PR quotes the FAIL line.
- tests/merge_rules_gates_test.sh, with its new head_green case, and merge_test.sh pass, on main's bash and on this branch.
- shellcheck and make check pass; gofmt -l . prints nothing; go vet ./..., go test ./... (internal/layers included) and scripts/select-tests.sh --run pass.
