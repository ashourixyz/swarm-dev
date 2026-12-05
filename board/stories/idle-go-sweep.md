---
kind: code
status: blocked
epic: helpers-flow-queues
port: true
depends_on: [flowq-py-numbers, helpers-shared-base, helpers-shared-sections]
needs: flowq-py-numbers: Round. touchesrows.Entry, Overlap and Deps are on main.; helpers-shared-base (the store file methods) and helpers-shared-sections (the runner that sends a ported section through the binary): this epic is planned ahead of them, so every story waits until both land
touches: [internal/idleslots/sweep.go, internal/idleslots/sweep_test.go, internal/idleslots/testdata/sweep.json]
estimate_lines: 290
easy: false
---

# Go that nothing runs yet: idle_slots' ready stories, clash rule, minute sweep and rows

Needs Round from flowq-py-numbers. internal/idleslots/sweep.go, as flow_idle_slots.py:205-235 and :236-285: Ready, the board's stories that are ready now (buildable, not held, readied or by the last commit to their status line, and not built since), with Buildable, the held set, Readied, BuiltSince and the status commit's time coming in as funcs, which idle-switch wires to idle-go-board, idle-go-spans and flowq-boardlog's BoardLogAt, so idle-switch keeps only a short root; Clashes(a, b), with each story's touches entries and depends_on coming in as funcs (idle-switch reads them through touchesrows.Entries and Deps), each read once; a shared build (a log-less build whose agents.tsv name two or more records are) may be a's own and spares no depends_on; overlap through touchesrows.Overlap; the sweep over the sorted span ends clamped to lo and hi, each piece judged at its midpoint: a story waits once and not while its own build runs; idle or none per epic by its conductor's runs; the all row apart, so an epic named all stays an epic; most ready; then the rows: the no-story line, the header, epics in name order then all, minutes rounded half to even. internal/idleslots' three files are built at once: each declares only unexported names prefixed by its own file (board, spans, sweep), and board.go alone has the package comment. A Go table pins each case to the Python's output over the same spans, recorded once into internal/idleslots/testdata/sweep.json; the PR shows the run. Cases: a story readied by a status commit, a held one and one built since, an epic named all, a clash with a build the story depends on, a shared build of two stories, one wait under two spans, points outside the window, a conductor run that began before lo, --epic with nothing ready.

**Done when:**
- (1) The Go test passes. (2) On a worktree copy without .git it goes red when Ready keeps a held story, when a story counts as waiting while its own build runs, when depends_on no longer spares a clash, and when the all row folds into an epic named all. The PR quotes the FAIL lines. (3) go test ./internal/layers/, go test ./... and scripts/select-tests.sh --run pass.
