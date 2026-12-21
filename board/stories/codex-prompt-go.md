---
kind: code
status: blocked
epic: port-conduct
risk: high
port: true
depends_on: [story-readers-go, review-shared-rules-go, frame-report-fields, readers-exit, port-story, port-merge]
needs: story-readers-go: brief.Items and brief.SecurityStory. review-shared-rules-go: Scope (SCOPE_RULE). frame-report-fields: the findings log's path.; the epics this one waits on (readers-exit, port-story): this epic is planned ahead of them, so every story waits until they land
touches: [internal/codexreview/prompt.go, internal/codexreview/prompt_test.go, internal/codexreview/testdata/prompt/, scripts/test-map.tsv:internal/codexreview row]
estimate_lines: 170
easy: false
---

# Go that nothing runs yet: codex's story prompt

Uses story-readers-go's brief.Items and brief.SecurityStory (internal/brief/items.go:41,69), review-shared-rules-go's Scope, internal/review's Declines (internal/review/declines.go:43) and frame-report-fields' findings-log path. bash's codex_story_prompt already reaches the first three and Declines through the binary (`_story-items`, bin/swarm.sh:865; `_security-story`, bin/lib/build.sh:892; `_declines`, bin/swarm.sh:884). New rules package internal/codexreview, prompt.go (it holds the package comment): Prompt (codex_story_prompt, bin/swarm.sh:874-890: the diff sentence, touches, Done when, From review, Scope, SECURITY_CHECKLIST for a story SecurityStory picks, and DECLINES_LINE with the declined rows when SWARM_PR is set; fails with no Done when item), byte for byte, SECURITY_CHECKLIST and DECLINES_LINE as Go constants. internal/codexreview imports internal/brief; brief never imports codexreview. No caller and no bash change until codex-review-go. risk high: it decides which stories' reviews carry the security checklist.

**Done when:**
- (1) Go tests from the bash's recorded outputs: Prompt with and without From review, a risk: high story, a story whose touches name a token (checklist), one with none (no checklist), SWARM_PR with two declined rows and with none, and no Done when. (2) On a worktree copy without .git, a Go test goes red with the security checklist given to every story and with the declined rows of another PR listed; the PR quotes the FAIL lines. (3) gofmt, go vet, go test ./... and the layer checks pass.
