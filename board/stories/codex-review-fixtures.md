---
kind: code
status: blocked
epic: port-conduct
port: true
depends_on: [start-fixtures, readers-exit, port-story, port-merge]
needs: start-fixtures: FX_HERDR, the claude stub and tests/diff_run.sh's masks.; the epics this one waits on (readers-exit, port-story): this epic is planned ahead of them, so every story waits until they land
touches: [tests/diff_fixtures_codex_review.sh]
estimate_lines: 280
easy: false
---

# Differential fixtures for every way codex-review ends, on the bash

Uses start-fixtures' herdr stub for the fallback cases. Tests only. tests/diff_fixtures_codex.sh covers only the declines list, and start-caller-fixtures runs one fallback start, so no fixture reaches codex-review's run, limits, retry, timeout or fallback skips. New tests/diff_fixtures_codex_review.sh with a codex stub on PATH that logs its argv and prints scripted output, the same command on both trees: reviewed; exit 3 (codex did not review: codex exited 3); codex = off; a CODEX_ASK_RE line with exit 0 (prompted); a usage limit with fallback_reviewer empty; a rate limit, then a review on the retry (SWARM_CODEX_RETRY_SECONDS=1, SWARM_FALLBACK_MIN_SECONDS=1); a rate limit on the retry too; output ending in three reconnect lines, and in a stream-disconnected line; a timeout (SWARM_CODEX_SECONDS=1, SWARM_CODEX_GRACE=1) with no fallback; SWARM_STORY with Done when and From review items, a risk: high story (the security checklist) and SWARM_PR with a declined row; a bad SWARM_PR, a bad SWARM_STORY, a missing story file and a story with no Done when item; the fallback skips: not in herdr, under FALLBACK_MIN_SECONDS left, and the name held by another story's fallback. Each compares stdout, stderr, exit, the files written (.swarm/codex/<story>.tail with its time masked, events.tsv's lines) and the stub calls. The codex stub uses only bash builtins, so codex-review-go's nopy line can bar tail, cut and the rest.

**Done when:**
- (1) tests/diff_run.sh --base origin/main HEAD and a head-against-head run are clean on every fixture in tests/diff_fixtures_codex_review.sh. (2) On a worktree copy without .git, the trees differ on the matching fixture with CODEX_RATE_LIMIT_RE's 429 form dropped, with the From review items dropped from codex_story_prompt, and with codex_keep_tail's header line changed; the PR quotes the diffs. (3) scripts/select-tests.sh --run passes.
