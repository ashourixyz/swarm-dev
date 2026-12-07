---
kind: code
status: blocked
epic: bash-retired
port: true
depends_on: [resume-report-outside, clean-env-go, upg-switch, loop-exit, port-frame]
needs: resume-report-outside: resume_report_test.sh driven from outside. clean-env-go: env_allowlist_test.sh's zdotdir check. upg-switch: upgrade_test.sh as it leaves it.; the epics this one waits on (loop-exit, port-frame): this epic is planned ahead of them, so every story waits until they land
touches: [tests/resume_report_test.sh:restore checks, tests/upgrade_test.sh:resume command checks, tests/env_allowlist_test.sh:restored-wrapper checks, docs/port/tests.tsv:rows of the three restore tests]
estimate_lines: 200
easy: false
---

# Tests-only: the restore tests run the stored resume command as herdr would, whatever program it names

Needs resume-report-outside (port-agent-starts: tests/resume_report_test.sh driven from outside), clean-env-go (port-agent-starts: env_allowlist_test.sh's zdotdir afresh check) and upg-switch (port-upgrade: tests/upgrade_test.sh as it leaves it). Tests only. tests/resume_report_test.sh (:96, :156, :165), tests/upgrade_test.sh (:69, :77, :354) and tests/env_allowlist_test.sh (:368-377) check the stored command's python3 -I and .py words, and run the .py by hand. Rewrite each so it reads the stored command from the .argv (or herdr's recorded argv) and runs it as herdr would, with the claude stub. Each check is on what the run does (the kept names and values, the ZDOTDIR scrub, the exit code) and on the command ending `claude --resume <id> <flags>`; no check names python3, -I or the .py. Every want string stays. They pass on the python3 form, so restore-wrapper-binary adds cases to them and changes none of these. docs/port/tests.tsv's rows for the three tests say so.

**Done when:**
- (1) The three tests pass on the base, and the checks the PR changes name no python3, -I or .py (an old-form text fixture aside, listed in the PR). (2) On a worktree copy without .git each still goes red, the PR quoting the FAIL lines: the restored run keeping a name outside Keep (env_allowlist); the ZDOTDIR scrub dropped from RestoreText (env_allowlist); the stored --resume id changed (resume_report); the upgrade's resume file not written (upgrade). (3) scripts/select-tests.sh --run passes.
