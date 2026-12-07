---
kind: code
status: blocked
epic: port-status
port: true
depends_on: [foundation-exit, port-lead-queue-agents]
needs: the epics this one waits on (foundation-exit, port-lead-queue-agents): this epic is planned ahead of them, so every story waits until they land
touches: [tests/diff_fixtures_stacked.sh, scripts/test-map.tsv:tests/diff_fixtures_stacked.sh row]
estimate_lines: 230
easy: false
---

# Differential fixtures for status's Stacked lines and a Stacked gh read cut at the deadline

Needs no story. Tests only: new tests/diff_fixtures_stacked.sh. Each fixture runs `swarm.sh status` on a project with a local bare origin, stories with worktrees, stacked and story events in events.tsv and a gh stub answering `pr list --head story/<p>`. Cases: a parent to merge (`<child>: merge origin/story/<p>`); a parent merged (`merge origin/<base> (<p> merged)`); a parent whose PR closed unmerged, and one whose branch origin lacks (`lost story/<p>`); a left-out parent with its PR open (no line) and after it merged (the base line); a gh failure and a parent name that is not a slug (`could not check`); a child whose branch origin lacks (its local branch read); a child under HERDR_ENV=1 with no builder in herdr's list (`(no builder)`); two children in one repo; and SWARM_REPORT_SECONDS=1 with the stub's pr list sleeping far past it (`could not check`, and the last line naming `gh pr`). The SSH transport and the git reads' deadline are status-fixtures-stacked-git's. Its scripts/test-map.tsv row.

**Done when:**
- (1) tests/diff_run.sh --base origin/main is clean on the new fixtures, both trees bash. (2) On a worktree copy without .git with stacked_child's left-out skip removed (bin/lib/merge.sh, the `[[ "${left}" != *" ${p} "* ...` line), tests/diff_run.sh against the unbroken tree reports the left-out fixture's difference. The PR quotes it. (3) scripts/select-tests.sh --run passes.
