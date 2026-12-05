---
kind: code
status: blocked
epic: port-reports
port: true
depends_on: [nopy-expect, port-board-readers, board-store, helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines, helpers-panes]
needs: nopy-expect: FX_EXPECT, which fx_moved_body sets; the epics this one waits on (port-board-readers, board-store, helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines, helpers-panes): this epic is planned ahead of them, so every story waits until they land
touches: [cmd/swarm/moved.go, cmd/swarm/moved_test.go, bin/ported/cost, bin/ported/review-yield, bin/ported/features, bin/swarm.sh:cost arm, bin/swarm.sh:review-yield arm, bin/swarm.sh:features arm, docs/port/exit-codes.tsv:cost row, docs/port/exit-codes.tsv:features row, docs/port/exit-codes.tsv:review-yield row, tests/diff_fixtures_moved.sh, tests/nopy_list.txt:moved_body line, tests/speed_list.txt:moved line]
estimate_lines: 120
easy: true
---

# swarm.sh cost, review-yield and features run in Go

Needs FX_EXPECT from nopy-expect. Planned ahead of its dependency epics (2026-12-04): it waits until foundation-exit, board-store, helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines, helpers-panes and port-board-readers land.
Each name prints one pointer line from moved() (bin/lib/reports.sh:588-592), with its text from the dispatch (bin/swarm.sh:808,814,821), and ignores any argument. cmd/swarm/moved.go holds the three entries and one pointer function: `swarm.sh <name> is now <where>: swarm.sh <run>`. Markers bin/ported/cost, bin/ported/review-yield and bin/ported/features. Delete their three dispatch arms. moved() stays for lessons until lessons-port. All three are in READ_ONLY_COMMANDS already, so that line does not change. The three are one rule in one function, so they port in one PR. New tests/diff_fixtures_moved.sh: fx_moved runs each name with and without an argument, and fx_moved_body runs the three in turn in one `bash -c`, two-tree, as dataset-switch's fx_dataset_body is (board/stories/dataset-switch.md:20), both trees running the same command: on a tree without bin/ported/cost it runs `swarm.sh cost`, `review-yield` and `features`, the bash; on a tree with it, the tree's binary directly as `cost`, `review-yield` and `features`, with the environment bash's frame hands binary_run (the SWARMDEV_ frame, and PATH and the gh shim's variables as swarm.sh sets them), never through swarm.sh, whose frame starts awk (port-frame's). So stdout, stderr, exit, files and calls are all compared, nothing is dropped, and nopy-expect's kept stdout holds the line. A fixture that runs nothing on one tree cannot match. It sets FX_EXPECT to cost's pointer line (nopy-expect). tests/nopy_list.txt gains `moved_body python3 awk sed perl` and tests/speed_list.txt gains moved. docs/port/exit-codes.tsv's cost, features and review-yield rows name the Go.

**Done when:**
- (1) tests/diff_run.sh --base <base> <head> on fx_moved and fx_moved_body shows no difference: the port plans none, so it has no allow entry. A regression is never allowed: a lost row or line, a changed figure or a changed exit is fixed, never allowed.
- (2) tests/removed_test.sh passes, and tests/nopy_test.sh passes with its line.
- (3) On a worktree copy without .git, removed_test.sh goes red when cost names the reviewers section. The PR quotes the FAIL line.
- (4) go test ./... and scripts/select-tests.sh --run pass.
