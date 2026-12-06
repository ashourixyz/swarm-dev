---
kind: code
status: blocked
epic: port-step-up
port: true
depends_on: [readers-exit, port-story, port-close]
needs: the epics this one waits on (readers-exit, port-story, port-close): this epic is planned ahead of them, so every story waits until they land
touches: [tests/step_up_signal_test.sh, scripts/test-map.tsv:tests/step_up_signal_test.sh row]
estimate_lines: 230
easy: false
---

# A test of what an interrupted step-up, resume and restart leave behind

Needs nothing from another story: step-up, `_step-up`, `step-up --resume` and restart are on main. Tests only, on the bash. New tests/step_up_signal_test.sh. A by-hand step-up, a `_step-up`, a `step-up --resume` and a restart each run on a stand-in project with the herdr stub's start call stalled on a FIFO. Each then gets TERM, INT and HUP in turn, sent to the command's process group as Ctrl-C or a pane's close sends them. One more case signals a step-up while the old pane's close is stalled. The bash's contract (lifecycle.sh:879,946,1012,1096-1116,1173,1325), checked from outside: the exit is 128 + the signal's number by hand, on a resume and on a restart, and STEP_UP_PARTWAY (4) with its text through `_step-up`; one step-up:failed line, `ok (exit <n>)`; the .step-up marker kept, with `closed` once the close ran; the note to a listed conductor, except on a resume; no start-error temp file left under TMPDIR; and the step lock gone after a resume or a restart. The case inside the close records what the bash does there and checks it the same way.

**Done when:**
- (1) tests/step_up_signal_test.sh passes on the bash for each command and each of the three signals. (2) On a worktree copy without .git each check goes red: step_up's EXIT trap dropped (no failed line), start_rung's TERM trap leaving its temp file, step_up_resume's lock kept after a signal, the note sent on a resume, and `_step-up` exiting 143 rather than 4. The PR quotes the FAIL lines. (3) scripts/select-tests.sh --run passes.
