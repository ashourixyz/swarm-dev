---
kind: code
status: blocked
epic: port-guard
port: true
depends_on: [upg-tests-first, readers-exit, port-merge, port-upgrade]
needs: upg-tests-first: tests/upgrade_fixture.sh's plugin cache with a binary per root and a swarm-dev-pre root, which case (c) runs on.; the epics this one waits on (readers-exit, port-merge, port-upgrade): this epic is planned ahead of them, so every story waits until they land
touches: [docs/port/tests.tsv:new test row, tests/guard_binary_there_test.sh]
estimate_lines: 220
easy: false
---

# Tests-only: after swarm.sh update, upgrade, an agent start or any other swarm.sh call, the session's first hook call finds its guard binary

From its plan's codex review: the new test sources bin/lib/binary.sh to call binary_find, which tests/port_tests_list_test.sh counts as `lib` reach, so this story adds the test's docs/port/tests.tsv row (AGENTS.md: a test that reaches inside the code adds its row).

Needs upg-tests-first (tests/upgrade_fixture.sh's plugin cache with a binary per root and a swarm-dev-pre root, which case (c) runs on and never copies). Tests only (the epic's Done when 4). New tests/guard_binary_there_test.sh. Each case starts from an installed copy: a copy of this tree with no .git, under a fake plugin cache, with no swarm binary, SWARMDEV_BIN unset, and tests/binary_fetch_stubs.sh's gh stub serving a release whose asset is make test's binary. After each route the test makes a session's first Bash call: it feeds a raw `gh pr merge 7` from a swarm project to that copy's hooks/merge-guard.sh, as hooks.json runs it, with CLAUDE_PLUGIN_ROOT the copy. It wants exit 2, the stderr line `merge-guard: blocked (gh pr merge).`, a new `merge-blocked: gh pr merge` line in events.tsv (the guard's own record, which a refusal by word never writes), and binary_find <copy> succeeding. Routes: (a) any other call, `swarm.sh status` in a fixture project; (b) `swarm.sh update`, with a claude stub whose plugin update records a second copy with no binary in installed_plugins.json, as tests/update_test.sh's does, and the hook from that new copy; (c) the newer copy's `swarm.sh upgrade` over upgrade_fixture.sh's scene, and the hook from that copy, which the moved agents load (upgrade puts its own bin first); (d) an agent start under the herdr and claude stubs the start tests use, and the hook from the copy the started session loads: the installPath the fixture's installed_plugins.json names (codex). Until pg-switch the hook is the Python, whose line needs no binary, so binary_find's check carries each case; pg-switch proves them again against the wrapper. Break points: binary_ensure returning 0 before its fetch; update not running the new copy's swarm.sh version.

Re-read (2026-12-24, reread-port-guard, main 07122aafa): swarm.sh update runs in Go now (update-switch, #2300): bin/swarm.sh's update arm runs binary_ensure and execs the binary's update entry (bin/swarm.sh:252-257), and the new copy's `swarm.sh version` is cmd/swarm/update.go's updateNewCopy (:99-122). So (b)'s break point breaks that Go, which make test in the copy builds. binary_ensure still runs on every other call (bin/swarm.sh:262) and in the version arm (:246), so (a), (c) and (d) keep their break point. Route (c) is bash's upgrade until port-upgrade's upg-switch puts it in Go; this story waits on that epic, and the lead re-reads (c) against the Go upgrade once upg-switch merges. upg-tests-first's re-read puts the fixture's older root and ENVV's PATH at tests/upgrade_fixture.sh:39-42 and :153.

**Done when:**
- (1) tests/guard_binary_there_test.sh and tests/port_tests_list_test.sh pass through make test TESTS=, every case on an installed copy with SWARMDEV_BIN unset. (2) Every gh call in the stub's log is one the stub serves: nothing reaches the network. (3) On a worktree copy without .git, binary_ensure returning 0 before its fetch turns cases (a), (c) and (d) red, and update skipping the new copy's swarm.sh version turns (b) red; the PR quotes the FAIL lines.
