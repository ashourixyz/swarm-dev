---
kind: code
status: ready
epic: stages-and-releases
touches: [scripts/stage-from.txt, scripts/stage-from.sh, tests/stage_from_test.sh, scripts/test-map.tsv, .github/workflows/diff-run.yml:dispatch inputs, .github/workflows/diff-run.yml:the stage step, AGENTS.md:§ Working on this repository - the stage exit dispatch line, scripts/allow/README.md:§ The stage run - the from input item]
estimate_lines: 100
easy: true
---

# One file names the stage and its from tag, and the stage dispatch reads it

Needs no story. Add scripts/stage-from.txt with one line, `3 v0.47.2`: stage 3, and the tag stable is on (board/stories/stage2-exit.md:64: stable moved to v0.47.2, 751121b). Add scripts/stage-from.sh [--file <path>] [<stage> [<from>]], the one reader. It prints `<stage> <tag>`: the typed values when given, else the file's (scripts/stage-from.txt beside it, or --file's, so a caller can hand it the base's copy). It fails, naming the file or the value, on anything but `<n> v<x>.<y>.<z>` with n from 1: an empty file, no file, `3 v0.47`, a from of `main`, one holding `/` and one starting with `-`. In diff-run.yml's dispatch, `stage` becomes optional with no default and `from` loses its default v0.31.2 (.github/workflows/diff-run.yml:16-25). The stage step (:141-149) takes both from the reader, so a typed `from` still wins and the lead can run from prerelease's tag before a bump (HLD:507). Fix the two docs that say v0.31.2: AGENTS.md:342 and scripts/allow/README.md:145. This is CI tooling in bash beside tests/diff_run.sh, not swarm.sh code (AGENTS.md:352). No swarm.sh output changes, so no allow entry.

**Done when:**
- tests/stage_from_test.sh: the reader prints `3 v0.47.2` for the repo's file and for the same line handed by --file, and passes typed `2 v0.45.0` through unchanged. It exits non-zero, naming the file or value, for `3 v0.47`, an empty file, no file, a typed `from` of `main`, of `v0.47.2/x` and of `-v1`. Each case is shown red by breaking the check it guards; FAIL lines in the PR body.
- The PR quotes one workflow_dispatch of diff-run.yml on its branch with stage and from left empty: the stage step's log names stage 3 and v0.47.2, read from scripts/stage-from.txt. It gives the run's URL and commit; the run's fixture results are not this story's.
- AGENTS.md's stage-exit dispatch line and scripts/allow/README.md § The stage run name scripts/stage-from.txt in place of v0.31.2. doc_check_test.sh passes.
- workflow_triggers_test.sh and zizmor pass: no new trigger, actions still SHA-pinned, persist-credentials false, read-only permissions.
