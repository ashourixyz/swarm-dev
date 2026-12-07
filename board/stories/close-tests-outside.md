---
kind: code
status: blocked
epic: port-close
port: true
depends_on: [readers-exit, port-agent-starts]
needs: the epics this one waits on (readers-exit, port-agent-starts): this epic is planned ahead of them, so every story waits until they land
touches: [tests/close_test.sh:fmv reader, tests/conductor_close_test.sh:events reader, docs/port/tests.tsv:tests/close_test.sh row, docs/port/tests.tsv:tests/conductor_close_test.sh row]
estimate_lines: 180
easy: false
---

# close_test.sh and conductor_close_test.sh read what close leaves from outside

Needs nothing from this epic or another. Tests only, on the bash (P2 step 1). (1) tests/close_test.sh's fmv (:117, 27 uses) sources bin/lib/board.sh to call get_fm. Replace it with a reader of the two files close writes: the story's state file (.swarm/board-state/stories/<slug>, its last `<key>:` line), else the story file's front matter. (2) tests/conductor_close_test.sh reaches inside only through merge_fixture.sh's events() and its EVENT_AWK, which sources agents.sh (merge_fixture.sh:336-337; used at :190-223). Read events.tsv with a reader of its own: the outcome is the fifth field without its key=value tail, as wait-pr-tests-outside does for merge_base_update_wait_test.sh. merge_fixture.sh stays as it is. (3) close_test.sh's leak check (:645-661) stays: docs/port/tests.tsv:37 retires it with the port, and close-switch deletes it. (4) close_exact_tab_test.sh already drives swarm.sh from outside: no change. (5) Grep tests/ for each function close-switch, tidy-switch and close-idle-switch delete (listed in their touches). The PR lists each test still calling or sourcing one, with its tests.tsv owner. A test whose row names another epic is listed, not rewritten. Update the two tests.tsv rows as docs/port/README.md's tests.tsv section says.

**Done when:**
- (1) tests/close_test.sh and tests/conductor_close_test.sh pass on the bash, and neither sources a file under bin/lib nor calls merge_fixture.sh's events(). The PR quotes each file's old and new source lines. (2) On a worktree copy without .git, each rewritten reader goes red: close_agent's attempts raised by 2 (fmv's reads), and the close-when-idle outcome text changed (the events reader). The PR quotes the FAIL lines. (3) The PR lists every test under tests/ that still names a function the three switch stories delete, with its owner. tests/port_tests_list_test.sh and scripts/select-tests.sh --run pass.
