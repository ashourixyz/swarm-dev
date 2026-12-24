---
kind: code
status: blocked
epic: port-upgrade
port: true
depends_on: [upgrade-gaps, readers-exit, port-step-up, port-conduct, port-review-agent, port-lead-wait, port-wait-pr]
needs: upgrade-gaps: the upgrade bash as https://github.com/ashourixyz/swarm-dev/pull/1425 leaves it (the `will move:` lines, the freshrun- and fresh- marks, a no-session builder's fresh start), which this ports in place of main's today.; the epics this one waits on (readers-exit, port-step-up, port-conduct, port-review-agent, port-lead-wait, port-wait-pr): this epic is planned ahead of them, so every story waits until they land
touches: [tests/upgrade_detached_test.sh:worker KILL case]
estimate_lines: 90
easy: false
---

# Tests-only: a KILL to the executing upgrade worker alone ends every call its rounds started

Needs upgrade-gaps: the upgrade bash as https://github.com/ashourixyz/swarm-dev/pull/1425 leaves it (the `will move:` lines, the freshrun- and fresh- marks, a no-session builder's fresh start), which this ports in place of main's today, whose worker this KILLs. Tests only, on the bash (P2 step 1), before upg-switch deletes upgrade_guard (bin/lib/lifecycle.sh:1119-1125). docs/reference-merging.md:1414 promises that a KILL to the worker, or to its process group, leaves none of the rounds' calls running. tests/upgrade_detached_test.sh pins only the group KILL (:246-254). Add the other half beside it, reusing that file's hang helpers (hang_wait, hang_clean, :159-175): with a herdr agent start hung mid-restart, KILL only the executing worker, the one child of the pid in .swarm/upgrade.pid that runs the rounds (found with pgrep -P, so the case drives both trees the same way: bash's dispatch child today, the Go once upg-switch lands). Within the existing bound, no process of the rounds is left, the hung start's included. The group-KILL case stays as it is. Break point for the mutation proof: upgrade_guard's KILL of its group.

Keep the flakes fixes in upgrade_detached_test.sh: the clock read of https://github.com/ashourixyz/swarm-dev/pull/1662 and the reap of https://github.com/ashourixyz/swarm-dev/pull/1669.

**Done when:**
- (1) The new case passes on the bash through make test TESTS=tests/upgrade_detached_test.sh, and so does the group-KILL case beside it. (2) On a worktree copy without .git, the new case goes red with upgrade_guard's `kill "KILL", -$g` removed; the PR quotes the FAIL line.
