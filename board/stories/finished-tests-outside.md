---
kind: code
status: blocked
epic: helpers-panes
costs: none
port: true
depends_on: [helpers-shared-base, helpers-shared-report]
needs: Nothing from helpers-shared: tests only.; helpers-shared-base (the store file methods, go-store-files) and helpers-shared-report (report.session_log in Go, go-report-logs): this epic is planned ahead of them, so every story waits until both land
touches: [tests/finished_test.sh, tests/events_tail_stall_test.sh:finished checks, tests/events_tail_stall_test.sh:header]
estimate_lines: 200
easy: false
---

# finished_test.sh and the finished half of events_tail_stall_test.sh drive swarm.sh next from outside

Tests only, against the bash; no file under bin/ changes. tests/finished_test.sh runs bin/lib/finished.py by its path (:11,:33), and events_tail_stall_test.sh's finished half runs it too (:63-70). docs/port/tests.tsv:71 gives finished_test.sh to this epic. Rewrite both to drive `swarm.sh next`. Each case's story is in an active epic of its own with no story file left on the board. next sends that epic to conduct when the story counts as finished (epic_built, bin/lib/board.sh:380, over stories_finished, :357-364), and to planning when it does not. Keep every case: a deleting commit that names story/<slug>; a squash-merged story's own work beside the board; a bookkeeping commit (a board/, close/ or epic/ subject) whose story events.tsv finished (finish ok, reconcile finished), and one whose finish failed; a re-scope, which counts as nothing; a deleted file whose last status was done or review, or that listed prs; a slug added again, which is open; an after: story, which never counts; and the tailed events.tsv (same_output). Cut the header clause that names finished.py (:2-6). panes-tests-outside edits the same header for stall.py: on a git conflict, keep both sides.

**Done when:**
- (1) Neither file names finished.py. (2) Both pass on the bash. (3) On a worktree copy without.git, a check goes red for each of finished.py's rules broken in turn: own work counted without the bookkeeping check, reconcile's finished lines ignored, a status of review not counted.
