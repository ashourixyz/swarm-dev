---
kind: code
status: blocked
epic: port-next
port: true
depends_on: [foundation-exit, port-release-gates]
needs: the epics this one waits on (foundation-exit, port-release-gates): this epic is planned ahead of them, so every story waits until they land
touches: [internal/boardstate/story.go, internal/boardstate/story_test.go, internal/boardstate/story_compare_test.go, internal/boardstate/testdata/story/, docs/port/tests.tsv:boardstate story_compare row]
estimate_lines: 220
easy: false
---

# Go that nothing runs yet: the story reads next shares with bash, with a test that compares them

Needs nothing from a story: front matter and internal/eventsoutcome are on main. Adds to internal/boardstate (next-epic-reads-go writes its doc.go; this file builds without it): IsEscalated (bin/lib/board.sh:1975), ResetAt (:3146), ImpossibleBlock (:2825), LastEvent (:3049, events.tsv through eventsoutcome's outcome rule), StoryPRs (bin/lib/lifecycle.sh:5071) and CostsTag (bin/lib/board.sh:2732). The one Go copy that reset-port (reset_at), hold-port and unblock-go (last_event) and finish-drop-go (is_escalated) wait on. Unexported names start with story. The bash copies stay for their callers across bin/lib, as next-epic-reads-go's do (contradictions, user), under internal/boardstate/story_compare_test.go. Go testdata records the bash's outputs, and each compare case skips once its bash function is gone: next-switch deletes impossible_block, so that case then runs on the testdata alone.

**Done when:**
- (1) The Go test passes, each want as the bash gave it: escalated with and without escalated_from:, a reset and none, an impossible block and a plain one, the last event of a slug among others, a short events row, prs: as a list and empty, and each costs tag.
- (2) The compare test passes, goes red on a worktree copy without .git when bash's last_event changes, and skips the impossible_block case when that function is removed. The PR quotes the FAIL line.
- (3) On a worktree copy without .git, the Go test goes red when LastEvent takes the first row, and when IsEscalated ignores kind. The PR quotes the FAIL lines.
- (4) go test ./..., the layer checks (internal/layers) and scripts/select-tests.sh --run pass.
