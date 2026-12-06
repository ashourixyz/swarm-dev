---
kind: code
status: blocked
epic: port-lead-queue-prs
port: true
depends_on: [next-arms, foundation-exit, port-next]
needs: next-arms: READ_ONLY_COMMANDS and RO_EXPECTED as it leaves them (shared touches part), and the _next-reads arm as the pattern.; the epics this one waits on (foundation-exit, port-next): this epic is planned ahead of them, so every story waits until they land
touches: [bin/swarm.sh:_lead-reads arm, bin/swarm.sh:READ_ONLY_COMMANDS, tests/events_test.sh:RO_EXPECTED, bin/lib/lifecycle.sh:lead_bridge_reads beside main_red_fix, cmd/swarm/lead_reads.go, cmd/swarm/lead_reads_test.go, tests/lead_reads_test.sh, docs/port/exit-codes.tsv:_lead-reads rows, scripts/test-map.tsv:tests/lead_reads_test.sh row]
estimate_lines: 290
easy: false
---

# One batched bash arm answers the reads the lead's PR lines need from bash

Needs next-arms: READ_ONLY_COMMANDS and RO_EXPECTED as it leaves them (a shared touches part), and its arm as the pattern. protected_holds, dropped_lines_what, review_pass, story_conductor, label_record, red_names_only, ci_data and clear_red_main stay bash while this epic builds: their epics wait on readers-exit, which waits on this one. P3: the Go takes each as a func, never a copy. One arm `_lead-reads <kind> [args]`, body lead_bridge_reads in bin/lib/lifecycle.sh beside main_red_fix, one bash start per kind per call. Kinds: holds (protected_holds); dropped-what <entry>... (one 0/1 each); review-pass <slug> <head>... (one 0/1 per pair); conductor <slug>...; label-record <label> <file>...; red-checks (stdin lines: red_names_only then ci_data, per line); ci-data (stdin lines through ci_data); clear-red <key> <head> <why> (clear_red_main, which takes its own fix lock as today). red_mains, main_red's pick and protected_holds urls are read before an entry starts, so bash passes them in on stdin and no kind serves them. no_agent_granted and conduct_epic come from next-arms' holds and report kinds. cmd/swarm/lead_reads.go: one Go func per kind, taking the bridge runner as a func (bridge-deadline, port-wait-pr, later hands it the bounded form), parsing as the bash callers do. The arm logs no command event: it joins READ_ONLY_COMMANDS (bin/swarm.sh:957) and tests/events_test.sh's RO_EXPECTED (:181), and clear_red_main still logs its own events. tests/lead_reads_test.sh drives `swarm.sh _lead-reads` from outside, sourcing no lib, so it needs no docs/port/tests.tsv row. Rows in docs/port/exit-codes.tsv and scripts/test-map.tsv.

**Done when:**
- (1) cmd/swarm tests with a stub runner: each kind's func parses the stub's output, and a failed bridge is an error, never an empty answer. (2) tests/lead_reads_test.sh runs each kind on a fixture project and gets the expected output: a held and an unheld PR, a dropped-lines entry and a path, a passing and a failing review pair, a conductor, a label record, a red check line cut by ci_data. Every kind but clear-red leaves events.tsv as it was, and clear-red adds only the main-green line clear_red_main logs. (3) On a worktree copy without .git, review-pass reading one pair only, and the arm taken out of READ_ONLY_COMMANDS, each go red; the PR quotes the FAIL lines. (4) shellcheck and make check pass; tests/events_test.sh passes; gofmt -l . prints nothing; go vet ./... and go test ./... pass, the layer checks included; scripts/select-tests.sh --run passes.
