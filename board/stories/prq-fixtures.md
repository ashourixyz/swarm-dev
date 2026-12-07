---
kind: code
status: blocked
epic: port-lead-queue-prs
port: true
depends_on: [foundation-exit, port-next]
needs: the epics this one waits on (foundation-exit, port-next): this epic is planned ahead of them, so every story waits until they land
touches: [tests/diff_fixtures_lead_prs.sh, tests/speed_list.txt:lead_prs_poll line]
estimate_lines: 290
easy: false
---

# Differential fixtures for wait --lead's PR, merge, base and plan lines

Needs no story. P2 step 5 needs fixtures that run the ported lines on both trees: no fx_ runs wait --lead today (tests/diff_fixtures_cmds.sh:19 is status on an empty project, and status never calls lead_queue). New tests/diff_fixtures_lead_prs.sh, one fx_ per case, each a project with gh, herdr and ps stubs that runs `swarm.sh wait --lead` once and prints its lines, exit status and stderr. The runner compares every file the run adds or changes under the root (tests/diff_run.sh:121), and masks only ISO times and pids (:338): so before it ends each fixture rewrites in place the epoch columns of .swarm/lead/held, bases and fixes and the inode in events-at, which differ between two runs. Cases: merge: plain, held p (paths, unreadable, dropped base lines), costs money, kept:; a cached green head re-read; a gh pr view that fails in the heads pass; a ci_gate head that exits 3; conflict: and unmerged: (both exits), UNKNOWN mergeable kept, a ps read that fails; a gh pr list that fails three passes in a row (the stderr warning); a base that cannot be told; main-red: in each exit form; stopped: (told marker, grace); planned:, plan-missing:, plan-stalled:; a merge line in events.tsv forcing a pass, and a merged story's lines dropped. fx_lead_prs_poll (one open PR with a merge: line and a conflict: line) is the speed case: tests/speed_list.txt gains the line lead_prs_poll.

**Done when:**
- (1) tests/diff_run.sh --base HEAD is clean over the new file, head against head, run twice. (2) On a worktree copy without .git with pr_lines' conflict: exit text changed, the run names fx_lead_prs_conflict as different; the PR quotes it. (3) Each fixture's output holds the line it is named for, and the heads-pass failure cases keep the lines the poll before them printed (the PR lists both). (4) scripts/select-tests.sh --run passes.
