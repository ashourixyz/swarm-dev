---
kind: code
status: blocked
epic: port-wait-pr
port: true
depends_on: [readers-exit]
needs: the epics this one waits on (readers-exit): this epic is planned ahead of them, so every story waits until they land
touches: [bin/swarm.sh:bridge arms for the red scan and watch, bin/swarm.sh:READ_ONLY_COMMANDS, tests/events_test.sh:RO_EXPECTED, tests/watch_opened_test.sh:bridge arm cases, docs/port/exit-codes.tsv:bridge arm rows]
estimate_lines: 130
easy: false
---

# The bash rules other epics own that the red scan and watch call get dispatch arms the Go can bridge

Needs nothing from this epic. Planned ahead of its dependency epics (2026-12-06): every story waits on readers-exit and the epics before it. Bash only; no output changes. The Go keeps one copy of each rule (P3) by running these through the bridge: `_ladder-step <slug> <trigger>` (ladder_step, port-step-up's), `_story-env <story file>` (story_env), `_review-on-head <slug> <sha>` (review_on_head) and `_agent-work-left <epic>` (agent_work_left). If port-next's Go already holds review_on_head or agent_work_left, that arm is not added and the PR says so. Each arm exits as its function returns, and `_story-env` prints what story_env prints. None is logged, so each joins READ_ONLY_COMMANDS and RO_EXPECTED, as `_step-up` and `_review-red-scan` are.

**Done when:**
- New cases in tests/watch_opened_test.sh drive each arm through swarm.sh: a step-up due and one not due (the ladder off); a story with env: names and one without; a reviewed head and an unreviewed one; an epic with agent work left and one with none. Each exit code and output is its function's.
- Each new case goes red on a worktree copy without .git with its arm's exit inverted; the PR quotes the FAIL lines.
- tests/watch_opened_test.sh and tests/events_test.sh pass; shellcheck and make check pass; scripts/select-tests.sh --run passes.
