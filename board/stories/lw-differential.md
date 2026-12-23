---
kind: code
status: blocked
epic: port-lead-wait
port: true
depends_on: [prq-fixtures, readers-exit, port-wait-agent, port-reconcile]
needs: prq-fixtures: tests/diff_fixtures_lead_prs.sh's scene helpers and masks, reused.; the epics this one waits on (readers-exit, port-wait-agent, port-reconcile): this epic is planned ahead of them, so every story waits until they land
touches: [tests/diff_fixtures_lead_wait.sh, tests/speed_list.txt:lead_wait_poll line, scripts/test-map.tsv:tests/diff_fixtures_lead_wait.sh row]
estimate_lines: 270
easy: false
---

# Differential fixtures for wait --lead's loop: its exits, its first read, the dropped lines and what it starts

Needs prq-fixtures: tests/diff_fixtures_lead_prs.sh's project scene (gh, herdr and ps stubs, one `wait --lead` per fixture, the masks of epoch columns) is reused, never copied. P2 step 5's fixtures for lw-switch. New tests/diff_fixtures_lead_wait.sh, one fx_ per case, each printing the run's lines, exit and stderr. Cases: `wait --lead 0` with nothing new (exit 1, no line); the timeout line (SWARM_LEAD_POLL=1, `wait --lead 1100`, exit 1); a timeout with a leading zero; a bad timeout, a bad SWARM_LEAD_POLL, SWARM_LEAD_HEADS_EVERY, SWARM_USAGE_EVERY and SWARM_LEAD_DRIVE, and --past with --lead (each its die on stderr and one wait-failed: exit 1 line); a first read with no .swarm/lead/seen (held: and idle: saved unprinted, a no-agent: line printed); a line naming a merged story dropped; a no-agent: line that a second herdr list drops (line_holds), and one it keeps; a red base head that starts a fix-main run (the fixture waits for the pid in .swarm/lead/fixes to end, then prints the fixes row and the log's run line); a review restart (its review-agent:restart event and .restart.pid, waited for). The overdue run: a fixes row whose run started 700 s ago, its pid a live stand-in in its own session whose command line holds `swarm.sh _fix-main` and the sha, which traps TERM and logs each one it gets, over two polls (SWARM_LEAD_POLL=1). bin/lib/lifecycle.sh:697-700 sends TERM to the group on every poll while the run lives, and writes the stop line only when the log does not already end with it (LEAD_FIX_SECONDS is 600, :437). tests/diff_fixtures_resend.sh already compares the resend pass. The body fixtures for the nopy check are lw-body-nopy's. fx_lead_wait_poll gets a tests/speed_list.txt line. Each fixture masks the fixes file's epoch columns and pids before it ends, and kills its stand-in.

Re-read (2026-12-23, reread-port-lead-wait, main df2b5b465): wait_lead now dies on a SWARM_LEAD_DRIVE that is not on or off (bin/lib/lifecycle.sh:1807), so that die joins the bad-value cases, set in FX_ENV. tests/diff_run.sh sets SWARM_LEAD_DRIVE=off before FX_ENV (:924), so no other fixture runs a tick of the drive (lead_drive, bin/lib/lifecycle.sh:1747-1755); the tick's rules are tests/wait_lead_drive_test.sh's and lw-loop-go's. The heads pass now also reads the open PRs' review-bot threads (`_lead-pr-threads`) and the PRs the merge queue dropped (queue_dropped_read, :508-515); tests/diff_fixtures_lead_heads.sh, lead_lines.sh and lead_prs.sh already compare those, so this file adds no case for them.

**Done when:**
- (1) tests/diff_run.sh --base <the PR's base> HEAD shows no difference on every fx_ of tests/diff_fixtures_lead_wait.sh, and two runs head against head show none either. (2) Each fixture's output holds what it names: the timeout: line and exit 1, the wait-failed: exit 1 lines, the fix-main run line in its log, the review-agent:restart event, and for the overdue run two TERMs in the stand-in's log and one stop line in the fix-main log. (3) The PR's speed job times lead_wait_poll on both trees, and the PR quotes its row (strace runs on Linux only).
- The fixture of the bad SWARM_LEAD_DRIVE prints its die on stderr and one wait-failed: exit 1 line, and goes red on a worktree copy without .git with that check removed from wait_lead; the PR quotes the diff lines.
