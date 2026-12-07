---
kind: code
status: blocked
epic: port-lead-wait
port: true
depends_on: [lw-wire, nopy-expect, next-body-nopy, readers-exit, port-wait-agent, port-reconcile]
needs: lw-wire: the --lead form in the binary, which both trees of its PR have. nopy-expect: FX_EXPECT. next-body-nopy: the stub plugin root it copies the pattern of.; the epics this one waits on (readers-exit, port-wait-agent, port-reconcile): this epic is planned ahead of them, so every story waits until they land
touches: [tests/diff_fixtures_lead_wait_body.sh, tests/nopy_list.txt:lead_wait body lines, scripts/test-map.tsv:tests/diff_fixtures_lead_wait_body.sh row]
estimate_lines: 200
easy: false
---

# Tests-only: body fixtures show the --lead form starts no python3, awk, sed, perl or curl while it does its work

Needs lw-wire (the --lead form, in the binary of both trees of this PR), nopy-expect (FX_EXPECT) and next-body-nopy (the stub plugin root). Tests only (P13). New tests/diff_fixtures_lead_wait_body.sh: body fixtures that run the binary straight, `<bin> wait --lead 0` with the SWARMDEV_ frame the fixture sets, never through swarm.sh, whose frame starts awk (bin/swarm.sh:123, port-frame's). SWARMDEV_HOME names a stub plugin root whose bin/swarm.sh answers `_lead-reads` with fixed lines equal to the real reads on the fixture's board, and logs each `_fix-main` and `review-agent` start and exits 0, starting no listed program. So the real detached children stay out of the check; lw-differential's fixtures cover them. Three fixtures, each on non-empty work: fx_lead_wait_body (a first-seen held: line prints), fx_lead_wait_resend_body (an idle agent with an unsent brief gets its Enter, in herdr's log) and fx_lead_wait_start_body (a red base head starts `_fix-main` and a due no-review: restart starts `review-agent`, both in the stub's log). Each runs the poll, checks its exit and the file it writes with shell builtins only, then prints a sentinel that FX_EXPECT names. tests/nopy_list.txt gains `lead_wait_body python3 awk sed perl curl`, and the same programs for lead_wait_resend_body and lead_wait_start_body.

**Done when:**
- (1) tests/nopy_test.sh passes with the three lines, and tests/diff_run.sh --base <the PR's base> HEAD is clean on the new file. (2) On a worktree copy without .git, each fixture goes red when the form returns before its work (before the fold, the resend Enter, the starts), and fx_lead_wait_body goes red once each for python3, awk, sed, perl and curl when the form starts that program by name; the PR quotes the FAIL lines.
