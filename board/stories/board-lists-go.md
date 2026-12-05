---
kind: code
status: blocked
epic: port-board-readers
port: true
depends_on: [frontmatter-compare, board-store, helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines]
needs: frontmatter-compare: proves internal/frontmatter's Reader reads front matter as fm and get_fm do; board-store and the helper epics (helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines): this epic is planned ahead of them, so every story waits until they land
touches: [internal/graph/lists.go, internal/graph/lists_test.go, internal/graph/testdata/lists/]
estimate_lines: 140
easy: true
---

# Go reads a front-matter list as slug_list, fm_list and story_deps do

A package with no caller yet. Uses internal/frontmatter's Reader (frontmatter-compare proves it equals fm and get_fm). Add internal/graph/lists.go: SlugList (bin/lib/board.sh:2891), FMList (:2887) and StoryDeps (:2884), rule for rule: brackets, commas, quotes, `#` comments, CR line endings and blanks. These are the one Go copy that hld-go, hld-plan-go, graph-go, costs-go and epic-guard-go use. Go testdata records the bash's outputs on a fixture board, so the test outlives the bash.

From epic-guard-go's review: also add RawStatus (bin/lib/board.sh:2036) and EpicHeading (:2109), which epic-ticket-go and stage-gate-go need.

**Done when:**
- `go test ./internal/graph/` passes, with cases from the bash's recorded outputs: a `#` comment, a CR line ending, a block list, quotes, an empty value and a missing key. The PR body shows a FAIL from a worktree copy where the `#` comment is kept.
