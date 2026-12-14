---
kind: code
status: blocked
epic: stages-and-releases
depends_on: [moved-call-rule, stage-from-file]
needs: moved-call-rule: diff_allow.py compare's --moved and its refusals. stage-from-file: both edit diff-run.yml's stage step.
touches: [tests/diff_run.sh:the --moved option, tests/diff_run.sh:usage, tests/diff_allow_test.sh:the diff_run.sh moved cases, .github/workflows/diff-run.yml:the stage step, scripts/allow/README.md:§ The stage run - moved calls, AGENTS.md:§ Working on this repository - the moved-call line]
estimate_lines: 150
easy: false
---

# diff_run.sh takes --moved for stage runs only, the stage dispatch passes it, and the real moved call passes

Needs moved-call-rule: diff_allow.py compare's --moved and its refusals. Needs stage-from-file: both edit diff-run.yml's stage step. Add `--moved` to tests/diff_run.sh. It is taken with --stage only; with --base or --only it exits 2 through bad(), as --base refuses --stage (tests/diff_run.sh:256-257). It forwards --moved to diff_allow.py compare. Widen usage()'s fixed sed range (tests/diff_run.sh:194) for the new header line. The dispatch's stage step passes --moved, so the stage exit runs the rule. The one real moved call is the `gh pr list ... isCrossRepository` that https://github.com/ashourixyz/swarm-dev/pull/1933 moved: a step `[bash <tree>/bin/swarm.sh wait --lead 0]` on v0.45.0, on calls:fg on v0.47.2, once per heads pass (board/stories/stage2-exit.md:40, scripts/allow/stage-2/prq-bases-switch.md). Prove the rule on it. Docs: scripts/allow/README.md § The stage run says what --moved passes and what stays red. AGENTS.md gets one line in the diff-run paragraph: --moved is for stage and tag runs only, --base and --only refuse it, and diff_allow_test.sh's cases hold it. The workflow passing --moved is the epic's rule itself; nothing a user runs changes.

**Done when:**
- tests/diff_allow_test.sh, through tests/diff_run.sh on its two tree copies with a seeded change: a read call that a backgrounded subshell makes on a and the foreground makes on b passes `--stage 1 --moved` with the `moved:` line and exit 0. The same trees under `--base` with no entry exit 1 with the DIFF. `--base --moved` and `--only <slug> --moved` exit 2 naming the flag. Each is shown red by breaking it; FAIL lines in the PR body.
- The real case, run once on a copy of the worktree without .git: with prq-bases-switch.md's hunks for one lead_queue_* fixture taken out of the copy, `tests/diff_run.sh --stage 2 --moved <v0.45.0 tree> <v0.47.2 tree> <that fixture>` prints `moved:` and exits 0, and the same run without --moved is red. The PR quotes both outputs with both trees' commits (8387ed8 and 751121b).
- `bash tests/diff_run.sh --help` prints the --moved line.
- workflow_triggers_test.sh and zizmor pass. scripts/allow/README.md and the AGENTS.md line say what the scope says; doc_check_test.sh passes.
