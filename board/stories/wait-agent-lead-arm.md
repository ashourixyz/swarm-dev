---
kind: code
status: blocked
epic: port-wait-agent
risk: high
port: true
depends_on: [wait-pr-frame-exit, tell-arms, tell-switch, review-rounds-go, stall-check, readers-exit]
needs: wait-pr-frame-exit: dispatch's ported line and EXEC_PORTED, beside which the route goes, and binary_dispatch_test.sh's stand-in pattern. tell-arms, tell-switch, review-rounds-go and stall-check: each edits a part of bin/swarm.sh's dispatch.; the epics this one waits on (readers-exit): this epic is planned ahead of them, so every story waits until they land
touches: [bin/swarm.sh:dispatch wait --lead line, bin/lib/lifecycle.sh:wait_command --lead part, tests/binary_dispatch_test.sh:wait --lead route cases]
estimate_lines: 110
easy: false
---

# dispatch keeps wait --lead on its bash, in the same process, once wait has a marker

Uses wait-pr-frame-exit's dispatch as it leaves it (its ported line and EXEC_PORTED) and tests/binary_dispatch_test.sh's stand-in ported commands. Bash only; no output changes. Today wait_command takes the lead form for any argv with --lead: lead_traps for --lead anywhere, the --past refusal, then wait_lead when --lead is first, and otherwise the rest of wait_command under those traps (bin/lib/lifecycle.sh wait_command). That part becomes wait_lead_form, which wait_command calls first, so nothing changes before the switch. dispatch runs wait_lead_form for a `wait` argv with --lead anywhere, after lead_rename and before the is_ported line. So once bin/ported/wait exists (wait-agent-switch), wait --lead keeps running its bash in swarm.sh's own process: the same pid, the same `swarm.sh wait --lead` command line lead_holder finds, its traps, its USR1 and its KILL, with no bridge (contradictions, user). The fall-through runs the binary's wait under lead_traps once the switch lands, as it runs the bash agent wait under them today. port-lead-wait removes the dispatch line. No `_wait` arm is added, so READ_ONLY_COMMANDS does not change.

**Done when:**
- (1) New cases in tests/binary_dispatch_test.sh, with a stand-in bin/ported/wait marker and a SWARMDEV_BIN stub that logs its argv and exits 9: `swarm.sh wait --lead` runs the bash lead form and never the stub, and its process's command line is `swarm.sh wait --lead`; `wait --past <sha> s --lead` prints its refusal and the wait-failed: line with today's exit and never runs the stub; `wait s 1000` runs the stub once; a `wait --lead` under the stand-in marker is still replaced by a new one (replaced:, 143). (2) On a worktree copy without .git, the --lead case goes red with the dispatch line moved after is_ported, and the lead-rename check (tests/wait_lead_test.sh's workspace label) with it moved before lead_rename; the PR quotes the FAIL lines. (3) tests/wait_lead_test.sh, wait_lead_lines_test.sh, events_test.sh, shellcheck, make check and scripts/select-tests.sh --run pass.
