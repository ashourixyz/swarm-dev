---
kind: code
status: blocked
epic: port-wait-agent
port: true
depends_on: [readers-exit]
needs: the epics this one waits on (readers-exit): this epic is planned ahead of them, so every story waits until they land
touches: [tests/wait_signals_test.sh, scripts/test-map.tsv:tests/wait_signals_test.sh row]
estimate_lines: 170
easy: false
---

# A test of wait's signals, its herdr refusal and its scaled resume, on the bash

Needs nothing. Tests only, on the bash. New tests/wait_signals_test.sh pins three things wait-agent-switch must keep. (a) Signals: with a herdr stub whose `agent wait` hangs, TERM, HUP and INT to the pid of a running `swarm.sh wait <agent>`, and to its process group, end it at once with 143, 129 and 130, and nothing of the run is left (pgrep on a marker the stub's sleep carries), as tests/events_test.sh's term_pid checks do for TERM alone. (b) The herdr refusal: with HERDR_ENV unset and with HERDR_ENV=0, `swarm.sh wait <agent>`, `wait --stall <agent>`, `wait --idle <agent>` and `wait --until-report <conductor>` print require_herdr's line and exit 1, and the herdr stub logs no call. `wait --past <sha> <slug> --until-report` still prints its own refusal first, as the bash checks it before require_herdr (bin/lib/lifecycle.sh wait_command). (c) The scale: the resume a wait sends on an API-error stop goes through deliver_prompt, whose prompt_settle naps a scaled 5 s (bin/lib/agents.sh:1223). Under SWARM_SLEEP_SCALE=0.01 that wait ends in under 2 s, and with SWARM_SLEEP_SCALE=1 it takes 5 s or more.

From the plan PR's codex pass: today a signal to the bash pid while herdr agent wait hangs ends wait at once but leaves its children running (the read-only wait path has no main_signal). This tests-only story checks that baseline: wait exits at once. Cleaning up the children is a behaviour change and its own fix story, not this one.

**Done when:**
- (1) tests/wait_signals_test.sh passes on the bash. (2) On a worktree copy without .git it goes red with `trap '' TERM` added to wait_command (the TERM cases), with require_herdr's call dropped from wait_command (the herdr cases, the stub then logging a call) and with prompt_settle's nap made a plain sleep (the scale case). The PR quotes the FAIL lines. (3) scripts/select-tests.sh --run passes.
