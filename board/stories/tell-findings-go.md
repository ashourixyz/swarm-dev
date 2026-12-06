---
kind: code
status: blocked
epic: port-tell
risk: high
port: true
depends_on: [readers-exit, port-agent-starts]
needs: the epics this one waits on (readers-exit, port-agent-starts): this epic is planned ahead of them, so every story waits until they land
touches: [internal/tellrounds/rounds.go, internal/tellrounds/rounds_test.go, internal/tellrounds/testdata/tails.tsv, scripts/test-map.tsv:internal/tellrounds row]
estimate_lines: 250
easy: false
---

# Go that nothing runs: which findings tells count as rounds, and the ladder's gates on them

Needs nothing from this epic or another: red-scan-reads-go's internal/eventreads build_started reader and tell-arms' arms come in as funcs in its Deps, filled by tell-wire; internal/eventsoutcome and internal/events are on main. risk high: it ports the top-rung hold, a safety stop that holds a build for the lead, and the step-up gate. New rules package internal/tellrounds. FindingsTold is findings_told (agents.sh:2916-2920): the slug's `tell` or `tell:findings` lines since a time (by default BuildStarted) whose outcome is ok or holds `herdr sent it the brief`, read through eventsoutcome, so a ` ~~ ` tail counts the same. RoundFields is tell_round_fields (:2342): round= and verdict=findings when the round is set. The gates follow tell_agent's order (:2304-2318), over a Rules interface. ReviewRound is read before the tell counts. On or above the top rung (TopRung, then TopRungSince for the time), the TOP_RUNG_FINDINGS-th tell since then (the top_rung_rounds setting) is held (TopRungHold): 0 dies with the held text, and any other code sends as usual. Otherwise, at STEP_UP_FINDINGS - 1 told (the step_up_findings setting), LadderStep runs with `findings-<N>` and the file. Its 0 dies with the stepped-up text after RoundFields, STEP_UP_PARTWAY (4) and STEP_UP_BUSY (5) die with their texts, and any other code goes on. With escalate_ladder empty the Go runs none of the ladder's rules, as top_rung and ladder_step return 1 at once (lifecycle.sh:1404,1658); a comment says so. The goal step (:2330-2338): `since` is read to the sub-second in the form python3's print(time.time()) gives, then the delivery, then FindingsGoal. If the goal fails, the line `tell:findings <slug> ok round=<r> verdict=findings` goes in through internal/events before the failure's own line. Every text is word for word.

From the plan PR's codex pass: top_rung_hold aborts the tell with die on an active step-up lock, an existing escalated_from, or a failure after writing the lead block (bin/lib/lifecycle.sh:1682-1691). The Go returns a fatal result bash can tell apart, and the tell still aborts on it; only an ordinary hold refusal goes on to send.

**Done when:**
- A hold that hits a step-up lock or an existing escalated_from still aborts the tell, in a stand-in test.
- (1) Go tests: FindingsTold gives the same count over events.tsv lines with and without a ` ~~ ` tail (tests/events_tail_agents_test.sh:99-107's targets as testdata), counting ok and herdr-sent tells and not `could not be read` or never-sent ones; each gate's outcome per exit code; the ladder off runs no ladder rule; a failed goal writes the ok line once. (2) Each goes red on a worktree copy without .git with its rule broken: a herdr-sent tell not counted, the top-rung count off by one, PARTWAY read as BUSY. The PR quotes the FAIL lines. (3) gofmt -l . prints nothing; go vet ./... and go test ./... (internal/layers included) pass; scripts/test-map.tsv maps internal/tellrounds.
