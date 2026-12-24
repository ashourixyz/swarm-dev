---
kind: code
status: blocked
epic: bash-retired
port: true
depends_on: [frame-go-wire, loop-exit, port-frame]
needs: frame-go-wire: dispatch gone, and the marker case gone from select_tests_test.sh.; the epics this one waits on (loop-exit, port-frame): this epic is planned ahead of them, so every story waits until they land
touches: [scripts/select_tests.py:reach, scripts/select_tests.py:--functions, scripts/select_tests.py:call graph, scripts/select_tests.py:header, scripts/select-tests.sh:--functions, scripts/select-tests.sh:header, tests/select_tests_test.sh:reach cases, tests/select_tests_test.sh:--functions cases, tests/select_tests_test.sh:bin fixture, tests/select_tests_test.sh:header, scripts/test-map.tsv:bin/swarm.sh row, scripts/test-map.tsv:bin row header comments, docs/running.md:select-tests --functions lines, docs/port/tests.tsv:tests/select_tests_test.sh row]
estimate_lines: 280
easy: false
---

# select_tests.py stops walking bash call graphs, and test-map's bin row selects every test

Needs frame-go-wire (port-frame: no dispatch in bin/swarm.sh for the call graph to stop at, and the marker case gone from select_tests_test.sh). scripts/ stays Python for contributors (HLD:105). With every command in Go, select_tests.py's reach (bin/swarm.sh and bin/lib/*.sh by function up to dispatch's arms, scripts/select_tests.py:62-69,415-498,631-738) has no dispatch to reach, so a bin/ change gives full. Remove the reach keyword, --functions and the call graph (SHELL_FILES, PY_FILES, OTHER_RUNNERS, DISPATCH, DEF, CASE, ARM and what only they use), with select-tests.sh's --functions usage and docs/running.md's --functions lines (:408-412). scripts/test-map.tsv's bin row (`bin/swarm.sh bin/lib/*.sh bin/lib/*.py reach ...`, :33) becomes an `all` row on the same paths, since every command starts through the wrapper, and its header comments (:18-23) say so; the bin/lib globs stay until their files go, so --check-map passes on every base. tests/select_tests_test.sh: its reach, --functions and bin fixture cases go; its floor, --known, --run, --check-map and rename cases stay (its tests.tsv row: retired-with: bash-retired).

Re-read (2026-12-24, reread-bash-retired, main 07122aafa): lines only. The call graph is SHELL_FILES to ARM (scripts/select_tests.py:62-69), and the reach keyword is KEYWORDS (:50) with its uses (:171, :192, :760). --pulls is new since the plan (:23, :802): it prints how many tests each changed path pulls in, which --run's over-half skip names; it reads the map's rows and stays. select-tests.sh's --functions is its usage line (:26) and --run's refusal (:39). The bin row's comments no longer sit above it: they are :18-23 and the row is :33, with two Go rows between.

**Done when:**
- (1) scripts/select_tests.py has no reach keyword, --functions mode or call graph, and select-tests.sh takes no --functions. (2) tests/select_tests_test.sh passes with its floor, --known, --run, --check-map and rename cases, and a new case shows a map row with `reach` fails to parse, naming its line. (3) git ls-files | python3 scripts/select_tests.py --check-map exits 0, and the PR shows --known on the base and the head for bin/swarm.sh, a cmd/ file, a hooks/ file and a docs/ file: the head selects the same tests or more. (4) On a worktree copy without .git, the bin row dropped from the map turns --check-map red for bin/swarm.sh; the PR quotes the line. (5) python3 -m py_compile scripts/select_tests.py, make check and scripts/select-tests.sh --run pass.
