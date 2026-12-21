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

Uses start-fixtures' herdr stub for the fallback cases. Tests only. tests/diff_fixtures_codex.sh covers the declines list and one fallback brief (fx_codex_fallback_project_brief, :73), tests/diff_fixtures_project_rules.sh the fallback brief's rules (:78,80), tests/diff_fixtures_story_readers.sh the story prompt (fx_story_readers_codex, :67), and start-caller-fixtures runs one fallback start (fx_start_fallback, tests/diff_fixtures_start_callers.sh:140), so no fixture reaches codex-review's run, limits, retry, timeout or fallback skips. New tests/diff_fixtures_codex_review.sh with a codex stub on PATH that logs its argv and prints scripted output, the same command on both trees: reviewed; exit 3 (codex did not review: codex exited 3); codex = off; a CODEX_ASK_RE line with exit 0 (prompted); a usage limit with fallback_reviewer empty; a rate limit, then a review on the retry (SWARM_CODEX_RETRY_SECONDS=1, SWARM_FALLBACK_MIN_SECONDS=1); a rate limit on the retry too; output ending in three reconnect lines, and in a stream-disconnected line; a timeout (SWARM_CODEX_SECONDS=1, SWARM_CODEX_GRACE=1) with no fallback; SWARM_STORY with Done when and From review items, a risk: high story (the security checklist) and SWARM_PR with a declined row; a bad SWARM_PR, a bad SWARM_STORY, a missing story file and a story with no Done when item; the fallback skips: not in herdr, under FALLBACK_MIN_SECONDS left, and the name held by another story's fallback. Each compares stdout, stderr, exit, the files written (.swarm/codex/<story>.tail with its time masked, events.tsv's lines, the codex-review line's codex= and findings= among them) and the stub calls. The codex stub uses only bash builtins, so codex-review-go's nopy line can bar tail, cut and the rest.


Re-read (2026-12-21, reread-port-conduct, main a77cdb52): codex-review's own events.tsv line now carries findings=<n> for a run that reviewed (codex_end, bin/swarm.sh:1054; codex_findings, :1058, counts CODEX_FINDING_RE lines, :1099), codex's log for reviewed and the fallback's findings file for fallback (:1010, :1235). An unreadable file gives findings=-. wait --lead's unpushed: line reads it as a clean round at 0. The fallback's brief also gained guard_rule's cd sentence (:1282). So the file gains a reviewed run whose output holds two finding lines, one with none, and a fallback whose findings file holds one.

**Done when:**
- (1) tests/diff_run.sh --base origin/main HEAD and a head-against-head run are clean on every fixture in tests/diff_fixtures_codex_review.sh. (2) On a worktree copy without .git, the trees differ on the matching fixture with CODEX_RATE_LIMIT_RE's 429 form dropped, with the From review items dropped from codex_story_prompt, and with codex_keep_tail's header line changed; the PR quotes the diffs. (3) scripts/select-tests.sh --run passes.
- The findings cases give findings=2, findings=0 and the fallback's findings=1 on the codex-review line, and on a worktree copy without .git the trees differ on them with codex_findings' count dropped from codex_end; the PR quotes the diff.
