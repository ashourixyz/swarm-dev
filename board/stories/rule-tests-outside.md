---
kind: code
status: blocked
epic: port-story
port: true
depends_on: [start-fixtures, readers-exit, port-agent-starts]
needs: start-fixtures: FX_HERDR and the claude stub the conductor's start runs under.; the epics this one waits on (readers-exit, port-agent-starts): this epic is planned ahead of them, so every story waits until they land
touches: [tests/epic_codex_test.sh:finding_rule checks, tests/pr_removes_story_test.sh:epic-end check, docs/port/tests.tsv:tests/epic_codex_test.sh row, docs/port/tests.tsv:tests/pr_removes_story_test.sh row]
estimate_lines: 140
easy: false
---

# The finding-rule and conductor epic-end checks read the briefs, not build.sh

No deps in this epic. Uses start-fixtures' herdr stub. Tests only, on the bash (P2 step 1). Two checks read the text of rules this epic moves to Go: tests/epic_codex_test.sh:33-42 seds finding_rule's body out of bin/ (its reasons, --reviewer escaped, the deferred-row line, and the one-copy count of the reviewer mapping), and tests/pr_removes_story_test.sh:266 greps build.sh for conduct_merge_rule's epic-end sentences (bin/lib/build.sh:317). Each reads the brief instead: finding_rule from `swarm.sh _review-brief`, the epic-end lines from the conductor's brief file `swarm.sh conduct <epic>` writes, under start-fixtures' herdr stub. The one-copy count becomes a count over the brief. The other checks of both files stay. Move both tests.tsv rows' epic from port-conduct to port-story, keeping each go_check (a user call, see contradictions).

**Done when:**
- (1) Both files pass on the bash, and neither check reads a file under bin/ (quoted in the PR). (2) On a worktree copy without .git, each rewritten check goes red with finding_rule's 'deferred when the round cap held' reason dropped and with conduct_merge_rule's epic-end sentence dropped; the PR quotes the FAIL lines. (3) tests/port_tests_list_test.sh and scripts/select-tests.sh --run pass.
