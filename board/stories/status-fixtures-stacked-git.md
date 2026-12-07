---
kind: code
status: blocked
epic: port-status
port: true
depends_on: [foundation-exit, port-lead-queue-agents]
needs: the epics this one waits on (foundation-exit, port-lead-queue-agents): this epic is planned ahead of them, so every story waits until they land
touches: [tests/diff_fixtures_stacked_git.sh, scripts/test-map.tsv:tests/diff_fixtures_stacked_git.sh row]
estimate_lines: 200
easy: false
---

# Differential fixtures for the Stacked fetch: no prompt over SSH, and each git read inside the report's deadline

Needs no story. Tests only: new tests/diff_fixtures_stacked_git.sh, with its own small project builder (one story with a worktree and one stacked parent), so it waits on no other fixture file. The origin is SSH-form, `fakehost:<path of a local bare repo>`. A fake ssh first on PATH logs its argv and GIT_TERMINAL_PROMPT, then runs the git-upload-pack command it is given against that local repo, so nothing reaches the network. A local bare origin never starts ssh, so only this form shows what stacked_lines guards (bin/lib/merge.sh:4577-4588). Each fixture prints that log beside status's output. Cases: a fetch over the fake ssh, the log showing `-o BatchMode=yes` and GIT_TERMINAL_PROMPT=0; the same with GIT_SSH_COMMAND naming the fake ssh by path (the `${GIT_SSH_COMMAND:-ssh}` branch); under SWARM_REPORT_SECONDS=1, the child's fetch sleeping far past the deadline: `could not check story/<child> on origin`, the skipped line naming `git fetch, git ls-remote`, and the log showing no ls-remote start; the child's fetch failing at once and ls-remote sleeping: ls-remote is cut at the report's deadline, not given a fresh REPORT_SECONDS, which the fixture prints as whether status ended within the deadline and 2 s. Its scripts/test-map.tsv row.

**Done when:**
- (1) tests/diff_run.sh --base origin/main is clean on the new fixtures, both trees bash. (2) On a worktree copy without .git, tests/diff_run.sh against the unbroken tree reports a difference with stacked_lines' `-o BatchMode=yes` dropped, with its GIT_TERMINAL_PROMPT=0 dropped, and with status_reads' git wrapper giving ls-remote `within "${REPORT_SECONDS}"` in place of report_read. The PR quotes each. (3) scripts/select-tests.sh --run passes.
