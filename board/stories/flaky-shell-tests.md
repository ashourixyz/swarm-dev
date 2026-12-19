---
kind: code
status: ready
fix: true
depends_on: []
touches: [tests/diff_run.sh:masked values, tests/diff_run_test.sh, tests/diff_fixtures_lead_stuck.sh:lead_stuck_bg, tests/diff_fixtures_wait_forms.sh:wait_conductor_no_report, tests/binary_fetch_test.sh:INT to the call's group, tests/merge_waiter_test.sh:cleanup, tests/wait_signals_test.sh:HUP to the group, tests/wait_lead_review_test.sh:wakes on green, tests/tell_mixed_test.sh]
estimate_lines: 150
easy: false
---

# Shell tests and differential fixtures do not go red on a slow runner

Each of these went red on 2026-12-19 with no fault in the change under test.
A red in the merge queue drops a good PR, and one on main stops every merge the installed swarm runs.
Read from CI's logs, or from the report named:

- diff-run `lead_stuck_bg`: `.swarm/lead/stuck` holds `idle:<epoch>`, and the two trees wrote it a second apart (`idle:1797704679` against `idle:1797704680`). It dropped #2467. The epoch in the next column is masked already.
- diff-run `wait_conductor_no_report`: one tree polled herdr three times in the fixture's window, the other twice. It turned main red at a4de96b5, a board-only commit.
- `tests/binary_fetch_test.sh`, "INT to the call's group: within 5 s swarm.sh exits, and no gh process, its child or .fetch-* folder is left": a `.fetch-*` folder was left at 5 s. It dropped #2467.
- `tests/merge_waiter_test.sh`: its cleanup rm found the fixture folder not empty, as something still wrote there (#2428).
- `tests/wait_signals_test.sh`, "a HUP to the group of a hanging wait leaves its herdr wait no longer running" (#2457, conduct-port-close's report; not confirmed as a flake).
- `tests/wait_lead_review_test.sh`, "once that workflow's pull_request run on the head is green, it wakes" (#2428, conduct-port-merge-base's report).

For each, find the cause and fix the test: mask the value, wait for the process, or wait for the state with a longer bound.
A bound that only makes the case slower to fail is fine. A retry of the whole case is not.
If a cause is in the code and not the test, such as a fetch that leaves its folder behind after INT, say so in the PR and leave the code to a story of its own.

Also delete `tests/tell_mixed_test.sh` and its rows in the list files. It tests bash's tell against the Go tell, and #2424 removed the bash.

**Done when:**
- The PR has one line for each case above: its cause, its fix, and how it was made to fail before the fix (a sleep put in the stub, for one).
- A fixture of tests/diff_run_test.sh has two trees write `idle:<epoch>` a second apart and reads them as the same, and still reads a changed word beside it as a difference.
- Each fixed case passes 10 runs in a row under load (`make test` running beside it), and the PR quotes the counts.
- scripts/select-tests.sh --run, shellcheck and make check pass.
