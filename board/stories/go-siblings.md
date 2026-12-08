---
kind: code
status: blocked
epic: v041-fixes-speed
fix: true
depends_on: [readonly-folder, ]
needs: readonly-folder: bin/readonly/ and tests/readonly/, where _go-siblings registers as read-only.; the epics this one waits on (): this epic is planned ahead of them, so every story waits until they land
touches: [internal/gosiblings/siblings.go, internal/gosiblings/siblings_test.go, cmd/swarm/go_siblings.go, bin/ported/_go-siblings, bin/lib/build.sh:story_brief siblings lines, bin/readonly/_go-siblings, tests/readonly/_go-siblings, tests/epic_briefs_test.sh:siblings case, docs/reference-building.md:go siblings line, scripts/test-map.tsv:internal/gosiblings row]
estimate_lines: 220
easy: false
---

# A builder is told which stories may build beside it in the same Go package, and the refs its pre-push check builds against

Needs readonly-folder: bin/readonly/ and tests/readonly/, where _go-siblings registers. Retires, with go-siblings-check, the memory note swarm-dev-sibling-stories-same-go-package. Two stories whose touches name different files in one Go package do not clash, so they build at once, and a redeclared name shows only in the merge queue (https://github.com/ashourixyz/swarm-dev/pull/1496, 2026-12-07). New rules package internal/gosiblings: Siblings(stories, slug) gives each other story in building or in review that neither depends on and whose touches add a .go file in a package directory this story's touches add one in. Refs(siblings, remote branches) gives the refs a pre-push build must merge: origin/story/<slug> for each sibling whose branch is on origin, and always origin/main. main is the durable source for a sibling that merged and left the board, since its files are on main. Entry `_go-siblings <slug> [--refs]` in cmd/swarm/go_siblings.go reads the board's stories through the store (internal/frontmatter, internal/touchesrows) and origin's story branches through the git adapter, at the time it runs. It prints `sibling <slug> <package dir>` lines, or with --refs one ref a line; marker bin/ported/_go-siblings. story_brief prints the sibling lines, and says the pre-push check (go-siblings-check) runs them. It writes nothing, so it registers as read-only the way readonly-folder sets up: the files bin/readonly/_go-siblings and tests/readonly/_go-siblings. cmd/swarm gains files from many stories of this epic at once: name every helper after its file, so two siblings never redeclare a name in the merge queue.

**Done when:**
- (1) go test ./internal/gosiblings/ passes with cases: two building stories adding files to internal/x (siblings); one depending on the other (not); different packages (not); a sibling with no branch on origin (no ref); --refs always naming origin/main. (2) tests/epic_briefs_test.sh, over a board fixture, lists the sibling in the brief. (3) docs/reference-building.md says so, its own item. Each case fails when its part is removed, proved on a worktree copy without .git (AGENTS.md).
