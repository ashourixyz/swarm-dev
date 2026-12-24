---
kind: code
status: blocked
epic: port-upgrade
port: true
depends_on: [upg-wire, nopy-expect, next-body-nopy, readers-exit, port-step-up, port-conduct, port-review-agent, port-lead-wait, port-wait-pr]
needs: upg-wire: the entry. nopy-expect: FX_EXPECT. next-body-nopy: the stub plugin root.; the epics this one waits on (readers-exit, port-step-up, port-conduct, port-review-agent, port-lead-wait, port-wait-pr): this epic is planned ahead of them, so every story waits until they land
touches: [tests/diff_fixtures_upgrade_body.sh, tests/nopy_list.txt:upgrade body lines, scripts/test-map.tsv:tests/diff_fixtures_upgrade_body.sh row]
estimate_lines: 220
easy: false
---

# Tests-only: the Go upgrade's body starts no python3, awk, sed, perl or curl

Needs upg-wire (the entry, in both trees' binaries in this PR), nopy-expect (FX_EXPECT) and next-body-nopy (the stub plugin root). Tests only (P13). New tests/diff_fixtures_upgrade_body.sh: body fixtures that run the binary straight, `<bin> upgrade e --foreground` with the SWARMDEV_ frame the fixture sets, never through swarm.sh, whose frame starts awk (bin/swarm.sh's SWARM_SLEEP_SCALE check, :128, port-frame's). Three fixtures, each on work that is not empty: fx_upgrade_body (a conductor and two idle builders moved: one handover, one ctrl+c pair and one start each, read from herdr's log with shell builtins) and fx_upgrade_closed_body (a gone session skipped as closed, the other two moved); fx_upgrade_detached_body (`<bin> upgrade e` with no --foreground: the starter's detached line and its `will move:` line, the worker waited for by its pid, then the log's tally), since the detached start is where the python3 setsid start (bin/lib/lifecycle.sh:1312) was. Each checks its exit and the version files with builtins only, then prints a sentinel FX_EXPECT names. tests/nopy_list.txt gains `upgrade_body python3 awk sed perl curl`, `upgrade_closed_body python3 awk sed perl curl` and `upgrade_detached_body python3 perl`: the detached worker is `bash swarm.sh upgrade`, whose frame starts awk (port-frame's), so that line names only the programs the starter and its guard drop.


Re-read (2026-12-24, reread-port-upgrade, main bd09e38f8): the body grew since the plan, and the fixtures reach each new part on work that is not empty: the what-changed read (upgrade_whats_new's sort and _whats-new, :1576-1586, and the detached starter's awk over the log, :1355-1357), with the agents on an older version and the fixture's gh stub answering the tag reads; the round's stories table (upgrade_stories' awk, :1829-1833) and the story-gone check; and the will move line's awk (:1553-1567). Each is Go in process once upg-wire lands, so the three lines stand as written.

**Done when:**
- (1) tests/nopy_test.sh passes with the three lines, and tests/diff_run.sh --base <the PR's base> HEAD is clean on the new file. (2) On a worktree copy without .git, each fixture goes red when the entry returns before its first restart, fx_upgrade_detached_body goes red when the starter starts python3 by name, and fx_upgrade_body goes red once each for python3, awk, sed, perl and curl when the entry starts that program by name; the PR quotes the FAIL lines.
- fx_upgrade_body's output holds the what-changed block before its `will move:` line, and fx_upgrade_detached_body's starter prints it too, so the read ran under the stubs; on a worktree copy without .git, fx_upgrade_body goes red when the what-changed read starts awk by name; the PR quotes the FAIL line.
