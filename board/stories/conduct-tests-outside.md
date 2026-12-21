---
kind: code
status: blocked
epic: port-conduct
port: true
depends_on: [start-fixtures, rule-tests-outside, rule-fixtures, readers-exit, port-story, port-merge]
needs: start-fixtures: FX_HERDR and the claude stub a conductor's start runs under. rule-tests-outside: its conductor-brief setup in tests/pr_removes_story_test.sh, which the board-pr checks reuse. rule-fixtures: tests/diff_fixtures_rules.sh and its conduct fixtures' setup, which the ladder fixture extends.; the epics this one waits on (readers-exit, port-story): this epic is planned ahead of them, so every story waits until they land
touches: [tests/pr_removes_story_test.sh:board-pr checks, tests/board_pr_kinds_test.sh:board_pr_merge_rule checks, tests/review_handoff_gaps_test.sh:conductor deferral check, tests/diff_fixtures_rules.sh:escalate_ladder conduct fixture, docs/port/tests.tsv:tests/pr_removes_story_test.sh row]
estimate_lines: 180
easy: false
---

# The conductor-brief checks that call or read build.sh read the brief swarm.sh conduct writes, and a conduct fixture sets escalate_ladder

Uses start-fixtures' herdr and claude stubs, rule-tests-outside's conductor-brief setup in tests/pr_removes_story_test.sh, and rule-fixtures' tests/diff_fixtures_rules.sh, which this extends. Tests only, on the bash (P2 step 1). Four checks reach code this epic deletes, and no planned story rewrites them: tests/pr_removes_story_test.sh:264-265 (awk of conduct_brief's body for the board-pr sentence) and :284-285 (grep of build.sh for board_pr_merge_rule's merge = human sentence and the board-PR wait sentence); tests/board_pr_kinds_test.sh:172-176 (sources build.sh and calls board_pr_merge_rule under merge = agent and human); tests/review_handoff_gaps_test.sh:576-577 (`lib 'conduct_brief e'` for the two deferral causes). Each reads the same sentence from .swarm/briefs/conduct-<epic>.md, which `swarm.sh conduct <epic>` writes before the start, under start-fixtures' stubs, as the epic-end check at tests/pr_removes_story_test.sh:266-283 already reads it; board_pr_kinds runs it once with merge = agent and once with human. The other checks of each file stay. rule-fixtures' fx_rules_conduct_ladder (tests/diff_fixtures_rules.sh:69) sets escalate_ladder, but no fixture sets step_up_findings, so the brief's ladder paragraph (bin/lib/build.sh:1551-1563) prints only the default 3: add one conduct fixture to tests/diff_fixtures_rules.sh with escalate_ladder set and step_up_findings = 5, so a Go copy that hard-codes the default 3 differs. The rows' owners in docs/port/tests.tsv are unchanged: only these checks move. pr_removes_story_test.sh's row (docs/port/tests.tsv:160) says the board-pr lines are still read out of bin/lib/build.sh; it now says they are read from the brief conduct writes.

**Done when:**
- (1) The three test files pass on the bash, and none of the four checks reads a file under bin/ or sources bin/lib; the PR quotes each check's old read and its new one. (2) tests/diff_run.sh --base origin/main HEAD and a head-against-head run are clean on the new escalate_ladder conduct fixture. (3) On a worktree copy without .git, each rewritten check goes red: pr_removes_story with conduct_brief's board-pr sentence changed, board_pr_kinds with board_pr_merge_rule's merge = human sentence given for agent, review_handoff_gaps with the deferral cause's 'from review round' text dropped; and the ladder fixture differs on a head tree whose ladder paragraph prints 3 for step_up_findings. The PR quotes the FAIL lines and the diff. (4) scripts/select-tests.sh --run passes.
- docs/port/tests.tsv's tests/pr_removes_story_test.sh row says the board-pr lines are read from the brief `swarm.sh conduct` writes, and tests/port_tests_list_test.sh passes.
