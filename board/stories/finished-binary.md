---
kind: code
status: blocked
epic: helpers-panes
costs: none
port: true
depends_on: [finished-tests-outside, helpers-shared-base, helpers-shared-report]
needs: Nothing from helpers-shared: Repo.Run, Store.ReadFile and Store.Stat, internal/eventsoutcome and register are on main. finished-tests-outside: the rewritten finished checks.; helpers-shared-base (the store file methods, go-store-files) and helpers-shared-report (report.session_log in Go, go-report-logs): this epic is planned ahead of them, so every story waits until both land
touches: [internal/finished/finished.go, internal/finished/finished_test.go, internal/iface/iface.go:GitCall, internal/adapter/git/git.go:Run stdin, internal/adapter/git/git_test.go:stdin, cmd/swarm/finished.go, bin/ported/_finished, bin/lib/finished.py, bin/lib/board.sh:stories_finished, docs/port/copies.tsv:finished.py row, bin/swarm.sh:_finished in READ_ONLY_COMMANDS, tests/events_test.sh:_finished in RO_EXPECTED, tests/diff_fixtures_finished.sh, tests/nopy_list.txt:fx_finished_body line, tests/speed_list.txt:finished line]
estimate_lines: 300
easy: false
---

# stories_finished runs the binary, and finished.py is gone

Needs finished_test.sh and events_tail_stall_test.sh's finished checks driving swarm.sh next, from finished-tests-outside. finished.py (67 lines) is in no other epic's list, and docs/port/tests.tsv:71 gives its test to this one. New rules package internal/finished: finished.py's rule (:1-67), rule for rule. The front matter keys come only after a leading ---, up to the next; a key's first line wins, an empty value too, and CRLF is tolerated. Use internal/frontmatter only where its rule is this one. finish and reconcile lines are read through internal/eventsoutcome (on main). It keeps BOOKKEEPING, board_own and the counting rule (:43-44, :51, :63). It runs one git log and one git cat-file --batch through iface.Repo.Run, which takes no stdin today (internal/iface/iface.go:22-27). Add a Stdin field to iface.GitCall, which the git adapter passes to git (internal/adapter/git/git.go:31-73); empty means no stdin, as now. Adding a field breaks no Repo test double. finished.py's git calls had no bound, and Repo.Run needs one: FINISHED_GIT_SECONDS, 60 s. A cut fails the entry as a git failure fails finished.py, which stories_finished swallows (board.sh:360). Entry _finished <board> <prefix> <ref> <events> in cmd/swarm/finished.go prints the story rows. board.sh's stories_finished runs it in place of python3. Delete finished.py and copies.tsv's events_outcome→finished.py row (:27). Marker bin/ported/_finished. _finished writes nothing, so each joins READ_ONLY_COMMANDS (bin/swarm.sh:884) and RO_EXPECTED (tests/events_test.sh:181).

**Done when:**
- (1) The checks finished-tests-outside rewrote pass, and on a worktree copy without.git go red with the Go counting own work without the bookkeeping check, ignoring reconcile's finished lines, and counting a slug twice. (2) tests/diff_run.sh --base <base> is clean on fixtures in tests/diff_fixtures_finished.sh that run `swarm.sh next` over a board repo: a story PR's merge, a squash-merged story, a bookkeeping deletion finished in events.tsv, a re-scope, a slug added again, a story file with CRLF front matter. (3) An adapter test shows Stdin reaching git (git hash-object --stdin), and an empty Stdin giving none. (4) tests/nopy_list.txt gains fx_finished_body with python3: it runs `swarm.sh _finished` on the board repo with a story PR's merge, with stdout, stderr and exit status dropped and nothing run on a tree with no bin/ported/_finished, so both trees match. tests/nopy_test.sh passes. (5) tests/speed_list.txt gains the story-merge fixture. (6) tests/events_test.sh passes.
