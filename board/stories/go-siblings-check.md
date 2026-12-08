---
kind: code
status: blocked
epic: v041-fixes-speed
fix: true
depends_on: [go-siblings, ]
needs: go-siblings: the `_go-siblings <slug> --refs` entry, which names the refs the check builds against.; the epics this one waits on (): this epic is planned ahead of them, so every story waits until they land
touches: [scripts/select-tests.sh:go siblings check, tests/select_tests_test.sh:go siblings cases, AGENTS.md:select-tests go siblings sentence]
estimate_lines: 150
easy: false
---

# select-tests.sh --run builds the branch merged with each open sibling and main before a push, and fails on a redeclared name

Needs go-siblings: the `_go-siblings <slug> --refs` entry, which names the refs to build against. Retires, with go-siblings, the memory note swarm-dev-sibling-stories-same-go-package; the PR says so. scripts/select-tests.sh --run, which every builder runs before a push (AGENTS.md), runs a check before its tests when the branch is story/<slug> and changes a .go file. It asks `$SWARMDEV_BIN _go-siblings <slug> --refs`, and for each ref merges it into a scratch worktree of HEAD made outside the checkout (`git worktree add --detach`, then `git merge --no-commit --no-ff <ref>`), then runs `go build ./...` there. A failed build or merge conflict fails the run, naming the ref and the first error; the scratch worktree is removed on every path. The builder's own worktree and the sibling's are never changed. The refs are read when the check runs, not when the brief was written. scripts/ is contributor tooling; the decision of which refs is the binary's.

**Done when:**
- (1) tests/select_tests_test.sh has a fixture repo with two stories adding different files to one Go package, each declaring func helper(): the check fails before the push, naming the sibling's ref, while the sibling is open on origin; and again after the sibling merged to main and left the board, naming origin/main. (2) In both cases git status in both original worktrees is unchanged and no scratch worktree is left (git worktree list). (3) A branch with no sibling and a clean main build passes. (4) AGENTS.md's select-tests paragraph says so, its own sentence. Each case fails when its part is removed, proved on a worktree copy without .git (AGENTS.md).
