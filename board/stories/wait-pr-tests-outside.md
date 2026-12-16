---
kind: code
status: blocked
epic: port-wait-pr
port: true
depends_on: [bg-running-binary, readers-exit]
needs: bg-running-binary: the `_bg-running` entry that bg_running_test.sh drives in place of agents.sh's bg_running.; the epics this one waits on (readers-exit): this epic is planned ahead of them, so every story waits until they land
touches: [tests/bg_running_test.sh:alive, tests/guard_forms_test.sh:lib, tests/merge_base_update_wait_test.sh:events reader, docs/port/tests.tsv:tests/bg_running_test.sh row, docs/port/tests.tsv:tests/guard_forms_test.sh row, docs/port/tests.tsv:tests/merge_base_update_wait_test.sh row]
estimate_lines: 200
easy: false
---

# The three tests docs/port/tests.tsv gives this epic drive swarm.sh from outside

Needs bg-running-binary's `_bg-running` entry. Planned ahead of its dependency epics (2026-12-06): every story waits on readers-exit and the epics before it. Tests only, on the bash; nothing under bin/ changes (P2's tests-only PR). Rewrite the three rewrite-from-outside tests docs/port/tests.tsv:34,92,109 gives this epic. (1) tests/bg_running_test.sh: alive() sources bin/lib/agents.sh to call bg_running; it runs `swarm.sh _bg-running` over the same transcripts instead. (2) tests/guard_forms_test.sh: lib() sources six libraries to call review_brief and conduct_brief; it runs `swarm.sh review-agent` and `swarm.sh conduct` with a herdr stub and reads the brief each command writes, keeping builder()'s `_brief` as it is. (3) tests/merge_base_update_wait_test.sh reaches inside only through tests/merge_fixture.sh's EVENT_AWK line, which sources agents.sh: it reads events.tsv with a reader of its own (the outcome is the fifth field without its key=value tail), and merge_fixture.sh stays as it is for its other tests. Every assertion stays. Their tests.tsv rows change as docs/port/README.md's tests.tsv section says.

**Done when:**
- The three tests pass on the bash, and none sources bin/lib or merge_fixture.sh's EVENT_AWK (each file's source lines are quoted in the PR).
- Each rewritten check goes red on a worktree copy without .git with what it guards broken (bg_running's cap dropped, a guard form left out of review_brief and of conduct_brief, the base-merged events line dropped); the PR quotes the FAIL lines.
- tests/port_tests_list_test.sh passes with the three rows changed; shellcheck and make check pass.
