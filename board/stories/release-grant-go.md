---
kind: code
status: blocked
epic: port-release
risk: high
port: true
depends_on: [patch-rules-go, store-start-methods, handover-report-go, readers-exit]
needs: patch-rules-go: Deps and gitBound; store-start-methods: Store.RemoveAll; handover-report-go: Store.MkdirTemp; the epics this one waits on (readers-exit): this epic is planned ahead of them, so every story waits until they land
touches: [internal/release/grant.go, internal/release/grant_test.go, internal/release/testdata/grant.json]
estimate_lines: 300
easy: false
---

# Go that nothing runs yet: under merge = human, which stories merged since the tag and whether an agreed HLD grants release over each

Needs patch-rules-go (port-release-gates): Deps (Repo, Host, Store, the board rel, in-repo) and gitBound; store-start-methods (port-agent-starts): Store.RemoveAll; handover-report-go (port-board-writers): Store.MkdirTemp. Listed for the user (carve-out): it ports a release check. Ports release_grant, release_done and release_story (bin/lib/merge.sh:3798-3872) rule for rule, each line as bash prints it: the board-outside-the-repo line; a view folder made with Store.MkdirTemp (unique, 0700, as mktemp -d; its failure line kept) and removed with Store.RemoveAll on every return, as the trap does. archive/tar is not on the allowed list (internal/layers/imports_test.go:19-23), so the view's files come from git ls-tree -z and git show through iface.Repo. origin's board at RELEASE_BASE (epics, hld, stories). The stories deleted from the tag to RELEASE_BASE by `git log -z --first-parent --diff-merges=first-parent --no-renames --diff-filter=D --name-only`, each read at its commit's parent. For each deleting commit, ls-tree its parent's epics once, then git show only the top-level .md names origin's epics lack, since origin's are laid over them (:3820-3821): a release with many deleting commits then costs one ls-tree each, not one show per epic. origin's done stories, by a status func the caller gives: get_fm's status with BOARD naming <view>/origin, so the board state (.swarm/board-state/stories/<slug>) applies as it does in bash (:3832; frontmatter.Reader with that board and the project dir, which internal/release may not import). Then release_done's `gh pr list --head story/<slug> --state merged --limit 100 --json mergeCommit` and its two merge-base --is-ancestor checks (0, 1 and 2 as today); the HLD over each story and its grants through two more funcs the caller gives (hld-go's ItemHLD and Grants), an unreadable grants: naming its HLD; the first failing story's line; the no-story line. Git under gitBound; the gh list bounded, as bash's was not (contradictions). Unexported names start with grant. Testdata recorded from the bash on a git fixture with fixed dates and identity and a fake CodeHost into internal/release/testdata/grant.json.

**Done when:**
- `go test ./internal/release/` passes, each want as the bash gave it: no deleted story; a story under an agreed HLD that grants release, under none, under a draft; grants: unreadable; a story deleted in a merge commit (its first parent only); a story branch's merge of the base not listed; a done story merged since the tag, before it, and with gh failing; a story done only in the board state and merged since the tag under no grant (refused); an epic gone on origin but present at the commit's parent; the board outside the repo.
- The view folder is gone after the pass, the no-story line, a refusal and a failed git log; a case counts the git starts for three deleting commits whose epics origin all has: one ls-tree each and no epic show.
- On a worktree copy without .git each break fails a case, and the PR quotes the FAIL lines: --first-parent dropped; origin's epics not laid over the commit's; release_done answering merged when gh fails; the status read without the board state; the view left behind on a refusal.
- `go test ./internal/layers/` passes.
