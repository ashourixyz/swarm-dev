---
kind: code
status: blocked
epic: port-next
port: true
depends_on: [foundation-exit, port-release-gates]
needs: the epics this one waits on (foundation-exit, port-release-gates): this epic is planned ahead of them, so every story waits until they land
touches: [tests/diff_fixtures_next_report.sh]
estimate_lines: 300
easy: false
---

# Tests-only: differential fixtures for the lines next prints after its step

Needs nothing from a story. Tests only, run on the bash first (P2). New tests/diff_fixtures_next_report.sh, for next_report's lines (bin/lib/board.sh:1110-1159) and the files it writes:
- queued: lines for a running conductor's queued PR (ci_gate stubbed);
- conduct_ready's lines (bin/lib/merge.sh:1950-2017): herdr's list failing, a running conductor stopped on auth, stuck and model, a reported conductor, another project's agent holding the name, an uncollected report, the merge-rule stop, no board change since the report, a backlog story listed not started, HERDR_ENV unset, a read cut at the deadline, a start that works and one whose conduct stub dies with one line, with events.tsv compared (one `conduct` line per start);
- unlisted: lines (a listed PR, an unlisted one, gh failing, a cut, a reply that is no list);
- the skipped line (SWARM_REPORT_SECONDS=1 and a slow stub); a release-held: line;
- a board edit during the report: the gh stub sets a ready story blocked during unlisted's read, and this run's idle lines still read the report's snapshot (bin/lib/board.sh:36-160), the next run the edit;
- idle: lines: a blocked story, a ready story past queue_minutes, an epic that can start, an active epic with no plan, and out-of-scope findings after a gate step;
- .swarm/lead/next-seen as written;
- `swarm.sh status`'s Next section, which runs next_lines and idle_warned (bin/lib/merge.sh:4678-4684).

**Done when:**
- (1) tests/diff_run.sh <main> <this branch> over every fixture in the file is clean, and each fixture's stdout holds the line it is named for; the PR quotes them.
- (2) On a worktree copy without .git, with next_report's queued lines moved after the step's 3rd line, with next_seen keeping a gone line, and with board_snap_read reading the file itself, tests/diff_run.sh <main> <copy> is red on those fixtures. The PR quotes the FAIL lines.
- (3) scripts/select-tests.sh --run passes.
