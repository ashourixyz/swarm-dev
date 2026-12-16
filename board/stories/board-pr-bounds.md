---
kind: code
status: blocked
epic: port-board-pr
risk: high
fix: true
depends_on: [split-critic-seconds, readers-exit]
needs: split-critic-seconds: its edit of bin/lib/lifecycle.sh:board_pr and of docs/reference-lead.md's board-pr entry, which this edits after.; the epics this one waits on (readers-exit): this epic is planned ahead of them, so every story waits until they land
touches: [bin/lib/lifecycle.sh:BOARD_PR_WAIT and BOARD_PR_LOCAL_WAIT, bin/lib/lifecycle.sh:origin_has, bin/lib/lifecycle.sh:board_read, bin/lib/lifecycle.sh:board_changes, bin/lib/lifecycle.sh:board_pr, tests/board_pr_bounds_test.sh, docs/port/swarm-names.tsv:SWARM_BOARD_PR_WAIT row, docs/port/swarm-names.tsv:SWARM_BOARD_PR_LOCAL_WAIT row, docs/reference-lead.md:swarm.sh board-pr entry, scripts/test-map.tsv:tests/board_pr_bounds_test.sh row]
estimate_lines: 200
easy: false
---

# Fix: board-pr's git and gh calls get a time bound, in bash, before the Go keeps it

Needs split-critic-seconds' edit of board_pr and of docs/reference-lead.md's board-pr entry, which this edits after. fix: true, a behaviour change on purpose: today a hung git or gh call hangs board-pr for ever, and the Go cannot keep 'no bound' (iface.Repo.Run refuses a Bound that is not positive, internal/iface/iface.go:106-108; internal/layers fails a gh start with no deadline). So the bounds land here, in bash, as writer-bounds does for the other writers. Each git and gh call in board_pr, origin_has, board_read and board_changes (bin/lib/lifecycle.sh:24-319) runs under within (bin/lib/merge.sh:3085), with one of two constants. BOARD_PR_WAIT=60 (SWARM_BOARD_PR_WAIT) for the calls that reach origin or GitHub: both ls-remotes, the push, the push --delete, gh pr list and gh pr create. BOARD_PR_LOCAL_WAIT=600 (SWARM_BOARD_PR_LOCAL_WAIT) for every local git call, the signed commit included: a kill mid-write can leave index.lock, and a signer may wait on the user. base_for's calls are base-port's. A call killed at its bound fails as that call failing does today where a die follows it: the same die text, exit 1. Where the call is bare under set -e (remote get-url, add -A, worktree list, worktree prune, branch -D) it exits 142, within's code, with no die line, where it exited with git's code; the PR lists each. Under within each call runs in a process group of its own, so an ssh passphrase or a signer prompt on the terminal stops until the bound; docs/reference-lead.md's swarm.sh board-pr entry gains one line naming the two waits and saying to use ssh-agent and an agent or GUI pinentry. docs/port/swarm-names.tsv gains the two rows at their sorted places. No fixture's output changes, since none hangs, so no allow-list entry; the PR says so (P14), and names board-pr-switch as the story that ports this bash.

**Done when:**
- (1) Each git and gh call in those functions runs under within with its constant; the PR lists them by function and constant. (2) New tests/board_pr_bounds_test.sh, each wait set to 1 and each hung stub starting a sleeping child: a git that hangs on ls-remote, and board-pr start ends within 10 s with 'cannot tell whether origin has'; a gh that hangs on pr list, and open ends within 10 s with 'gh cannot list the PRs on'; a git that hangs on push, and open ends with 'cannot push'; a git that hangs on a signed commit (BOARD_PR_LOCAL_WAIT=1), and open ends with 'the commit failed in'; a git that hangs on worktree prune, and done exits 142 with no die line. In each case no process of the hung call's group is left. (3) On a worktree copy without .git, each case goes red with its within dropped; the PR quotes the FAIL lines. (4) tests/board_pr_test.sh, board_pr_kinds_test.sh, doc_check_test.sh and port_swarm_names_test.sh pass; shellcheck, make check and scripts/select-tests.sh --run pass.
