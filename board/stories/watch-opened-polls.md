---
kind: code
status: ready
epic: flakes
touches: [tests/watch_opened_test.sh:no-clone polling-count checks]
estimate_lines: 40
easy: true
---

# Let watch_opened_test's two no-clone checks pass when the watch lists a fourth time before the stop

Cause (the plan's survey, from all 7 failed jobs): `watch_for` stops once it sees 3 open-PR list calls, checking every 0.2 s (tests/watch_opened_test.sh:114-118).
The watch lists every 0.12 s (`SWARM_SLEEP_SCALE=0.002`), so a 4th read can land before the stop.
The checks at :246 and :263 assert exactly 3 svc reads and get 4.
Fix only these two checks: at least 3 open-PR list reads of svc, and none of any other repo, as :228 does with `1+`.
It failed on main 5 times and in the merge queue twice, from 2026-12-12 09:47 to 2026-12-13 08:15, so it is the most expensive of the six.
Tests only, so it ships in a patch with no fix flag.

Port stories that run this file: watch-arms adds bridge arm cases to it (another part); watch-switch repeats its mutation proofs on the Go and runs it as main has it; wait-pr-frame-exit runs it as main has it. All are blocked on readers-exit, and their re-read picks up the new checks.

**Done when:**
- The checks at tests/watch_opened_test.sh:246 and :263 assert at least 3 svc list reads and zero list reads of any other repo, and no longer an exact count of 3.
- Fix removed: on a worktree copy without .git, with `watch_for`'s 0.2 s check raised so the watch always lists a 4th time first, main's two checks go red and the new ones pass. The PR quotes main's FAIL lines and the new ok lines.
- Can fail, each on a worktree copy without .git, for each new check: with the watch also listing a second repo beside svc, it goes red; with the svc reads cut to 2, it goes red. The warning and polling output the checks expect stay as they are. The PR quotes the FAIL lines.
- `make test TESTS=tests/watch_opened_test.sh`, shellcheck and `make check` pass.
- Repeat runs: the builder reruns its own PR's test-shard job that runs watch_opened_test.sh 10 times with `gh run rerun --job`, and links each attempt with the head it ran on. All are green.
- The PR checks every `watch_for` copy (tests/watch_test.sh:77, tests/merge_base_update_wait_test.sh:290) for a count that grows with the polls, and lists any it finds for the lead. tests/watch_test.sh:118 counts a read that happens once, so it is not one.
