---
kind: code
status: blocked
epic: port-story
risk: high
port: true
depends_on: [readers-exit, port-agent-starts, rule-fixtures]
needs: nopy-expect: FX_EXPECT, which the body fixtures set.
touches: [internal/brief/items.go, internal/brief/items_test.go, internal/brief/testdata/items/, cmd/swarm/story_readers.go, bin/ported/_story-items, bin/ported/_security-story, bin/swarm.sh:story_items, bin/lib/build.sh:security_story, bin/lib/build.sh:SECURITY_WORDS_RE, tests/diff_fixtures_story_readers.sh, tests/nopy_list.txt:story_items_body line, tests/nopy_list.txt:security_story_body line]
estimate_lines: 220
easy: false
---

# security_story and story_items run in Go, as the one copy the builder, review and codex briefs read

Written with epic: port-story, not port-conduct: brief-go's Go codex_rule calls security_story (bin/lib/build.sh:226), and brief-go deletes the bash codex_rule, yet neither brief-go nor builder-rules-go names security_story (board/stories/brief-go.md; builder-rules-go.md), and no story owns story_items, which three briefs read: codex_story_prompt (bin/swarm.sh:906-908), review_agent (build.sh:793) and review_brief (build.sh:1782). review-brief-switch's scope reads the Done when 'through internal/sections', but internal/sections is the report sections registry (internal/sections/conductor_wakes.go), so it has no such reader. One owner before all three consumers ends the double copy. Needs nothing from a story: front matter through internal/frontmatter (on main), and nopy-expect's FX_EXPECT. New file internal/brief/items.go: Items (story_items, bin/swarm.sh:892: the text on a bold heading's line, then the non-blank lines to the next bold line or markdown heading) and SecurityStory (security_story, build.sh:1436: risk: high, or SECURITY_WORDS_RE, case-blind, in the touches and the scope text before the first bold line; auth not followed by o), with SECURITY_WORDS_RE a Go constant. Entries `_story-items <file> <heading>` and `_security-story <file>` (exit 0 when picked, 1 when not) in cmd/swarm/story_readers.go, with markers. Bash story_items and security_story become one binary_run line each (P3). internal/brief may not import internal/codexreview; codexreview imports brief. risk high: it decides which stories get the security pass.

From the plan PR's codex pass: port-story's builder-rules-go and brief-go port codex_rule and need these readers, so this story moves into port-story, waits on that epic's own blockers (readers-exit, port-agent-starts) and not on port-story itself, and those two stories depend on it. It adds its own nopy line rather than wait on nopy-expect.

**Done when:**
- (1) Go tests from the bash's recorded outputs: Items with text on the heading line, a blank line inside, a heading that ends it, a bold line that ends it and a missing heading; SecurityStory for risk: high, a touches entry naming a token, a scope word, the word author (not picked), a word after the first bold line (not picked) and a story with none. (2) tests/diff_run.sh --base <base> HEAD is clean on tests/diff_fixtures_codex.sh and on rule-fixtures' review fixtures; new body fixtures fx_story_items_body and fx_security_story_body set FX_EXPECT; tests/nopy_list.txt has `story_items_body python3 awk sed perl` and `security_story_body python3 awk sed perl grep`, and tests/nopy_test.sh passes. (3) tests/review_agent_test.sh, guard_forms_test.sh and review_handoff_gaps_test.sh pass. (4) On a worktree copy without .git, a Go test goes red with Items stopping at a blank line, with SecurityStory picking author, and with the scope read past the first bold line; the PR quotes the FAIL lines. (5) go test ./..., the layer checks and scripts/select-tests.sh --run pass. On a worktree copy without .git, tests/nopy_test.sh goes red on the body fixture with the entry returning before its body (FX_EXPECT unmet); the PR quotes the FAIL line.
