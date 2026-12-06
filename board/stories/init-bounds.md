---
kind: code
status: blocked
epic: port-board-pr
risk: high
fix: true
depends_on: [readers-exit]
needs: the epics this one waits on (readers-exit): this epic is planned ahead of them, so every story waits until they land
touches: [bin/lib/lifecycle.sh:INIT_WAIT, bin/lib/lifecycle.sh:init_check, bin/lib/lifecycle.sh:origin_head, bin/lib/lifecycle.sh:init_ci, bin/lib/lifecycle.sh:init_hook, bin/lib/lifecycle.sh:init_commit_step, tests/init_bounds_test.sh, docs/port/swarm-names.tsv:SWARM_INIT_WAIT row, docs/reference-merging.md:swarm.sh init entry, scripts/test-map.tsv:tests/init_bounds_test.sh row]
estimate_lines: 120
easy: false
---

# Fix: init's git calls and make -n check get a time bound, in bash, before the Go keeps it

Needs no story. fix: true, a behaviour change on purpose: today a hung git read or a make -n check that never ends hangs init for ever, and the Go must bound each one (iface.Repo.Run refuses a Bound that is not positive). INIT_WAIT=60 (SWARM_INIT_WAIT): init_check's rev-parse, origin_head's symbolic-ref and config core.sshCommand, init_ci's and init_hook's git calls (rev-parse --git-path, the config reads), init_commit_step's ls-files and diff --quiet, and make -n check run under within (bin/lib/merge.sh:2749). init's git calls are local reads, so one constant serves. origin_head's ls-remote keeps ORIGIN_ASK_SECONDS and its own kill. A call killed at its bound fails as that call failing does today: init_check dies with its text ('not in a git repo' for the rev-parse); a make past the bound prints the no-check-target line; a commit-step read past it counts the file as not tracked, as a failing ls-files does. docs/reference-merging.md's swarm.sh init entry gains one line naming the wait. docs/port/swarm-names.tsv gains its row. No fixture's output changes, so no allow-list entry; the PR says so (P14), and names init-switch as the story that ports this bash.

**Done when:**
- (1) Each of those calls runs under within with INIT_WAIT; the PR lists them by function. (2) New tests/init_bounds_test.sh with SWARM_INIT_WAIT=1, each hung stub starting a sleeping child: a make that hangs, and init ends within 10 s with its no-check-target line; a git that hangs on rev-parse --show-toplevel, and init ends within 10 s with 'not in a git repo'. In each case no process of the hung call's group is left. (3) On a worktree copy without .git, each case goes red with its within dropped; the PR quotes the FAIL lines. (4) tests/init_test.sh, conduct_preflight_test.sh, doc_check_test.sh and port_swarm_names_test.sh pass; shellcheck, make check and scripts/select-tests.sh --run pass.
