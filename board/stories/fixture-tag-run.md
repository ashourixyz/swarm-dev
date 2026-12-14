---
kind: code
status: blocked
epic: stages-and-releases
risk: high
depends_on: [stage-from-file, moved-call-flag, tag-run-select]
needs: stage-from-file: scripts/stage-from.sh and scripts/stage-from.txt, and both edit the dispatch inputs. moved-call-flag: diff_run.sh's --moved, and both edit the stage step. tag-run-select: scripts/tag-run.sh and tests/tag_run_test.sh.
touches: [.github/workflows/diff-run.yml:dispatch inputs - the since input, .github/workflows/diff-run.yml:the tag-run base step, .github/workflows/diff-run.yml:the tag-run step, .github/workflows/diff-run.yml:the stage step - the since condition, scripts/tag-run-pr.sh, scripts/tag-run.sh:the diff_run call, tests/tag_run_test.sh:the pr wrapper cases, scripts/test-map.tsv, scripts/allow/README.md:§ On each PR - the tag run, AGENTS.md:§ Working on this repository - the tag-run lines]
estimate_lines: 190
easy: false
---

# A PR that adds or edits a fixture runs it against the stage's from tag in CI

Needs stage-from-file: scripts/stage-from.sh and scripts/stage-from.txt, and both edit the dispatch inputs. Needs moved-call-flag: diff_run.sh's --moved, and both edit the stage step. Needs tag-run-select: scripts/tag-run.sh. This is the epic's from-tag-run story. The six group-1 re-read gates wait on it (board/epics/stage3-order.md:48), and its closure (stage-from-file, moved-call-rule, moved-call-flag, tag-run-select) holds no port story. In diff-run-repeat (.github/workflows/diff-run.yml:104-149), on pull_request only and behind the board-only gate, add two steps. A base step copies diff-run-shard's merge-base rule (:69-88), since diff-run-repeat checks out no base. A tag-run step takes scripts/tag-run-pr.sh from the base when the base has it, else the head's, as the gate takes board-only.sh (:65-67), and runs it. New scripts/tag-run-pr.sh <base> <workspace>: it takes scripts/stage-from.txt, scripts/stage-from.sh and scripts/tag-run.sh from the base the same way, so a PR is never judged by a tag or a selection it changed. It checks the tag out by its exact refs/tags/ name as the stage step does (:146-148) and runs tag-run.sh with --moved, the tag tree, the workspace and the base worktree. A missing or bad stage-from line, a tag the checkout cannot read and a base it cannot find each fail the step, naming it. tag-run.sh's diff_run call gains --moved. New optional dispatch input `since`, checked as v<x.y.z> and read as refs/tags/<since>: when set, the dispatch runs tag-run.sh with that tag as the since tree in place of the stage step. The backfill: dispatch once on this branch with since = the tag scripts/stage-from.txt holds, which runs every fixture added or edited since the tag against it. A difference there is covered in this PR by hunks in the entry of the merged story whose change made it, under scripts/allow/stage-<n>/, and each entry file it edits goes in touches. scripts/allow/README.md § On each PR says how the tag run picks, that it reads its tag and its picker from the base, and who covers a red tag run. Workflows stay SHA-pinned and read-only, and CI gains no LLM cost (rules.md:29).

**Done when:**
- tests/tag_run_test.sh, on a stand-in repo with a base and a head commit: tag-run-pr.sh reads the base's tag when the head changes scripts/stage-from.txt, runs the base's picker when the head changes scripts/tag-run.sh to pick nothing, and uses the head's copy when the base has none. A bad stage-from line and an unreadable tag each fail naming it. Each is shown red by breaking it; FAIL lines in the PR body.
- The PR's own pull_request CI run on its head commit shows the tag-run step ran: the base line, the stage and tag read from the base's scripts/stage-from.txt, and tag-run.sh's line. The PR quotes the run's URL, commit and those lines.
- The PR quotes the backfill dispatch on its branch with since = the tag scripts/stage-from.txt holds: its URL, commit and each picked fixture's line (same, moved: or skipped). The run is green. Each fixture that differed on the way is named beside the merged entry whose hunks this PR added for it.
- workflow_triggers_test.sh and zizmor pass: no new trigger, SHA pins, persist-credentials false, read-only permissions.
- AGENTS.md's diff-run paragraph says a PR's new or edited fixtures also run against the tag. scripts/allow/README.md § On each PR says what the scope says. doc_check_test.sh passes.
