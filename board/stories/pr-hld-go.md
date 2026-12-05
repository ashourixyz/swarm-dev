---
kind: code
status: blocked
epic: port-board-readers
risk: high
port: true
depends_on: [plan-pr-go, protected-paths-go, pr-contents-go, plugin-repo-go, ci-gate-go-files, board-store, helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines]
needs: plan-pr-go: the plan-PR rules; protected-paths-go: Protected and OwnRepo; pr-contents-go: Contents; plugin-repo-go: plugin.Repo's answer, passed to OwnRepo; ci-gate-go-files: the files-status mode that lists the PR's changed files with status; board-store and the helper epics (helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines): this epic is planned ahead of them, so every story waits until they land
touches: [internal/merge/prhld.go, internal/merge/prhld_test.go, internal/merge/testdata/prhld/]
estimate_lines: 290
easy: false
---

# Go finds the HLD over a PR, in internal/merge, from its stories or the board files it touches

Listed for the user: the grant decision, in the protected package. A function with no caller yet; it only assembles. Add internal/merge/prhld.go: PRHLD carries pr_hld (bin/lib/board.sh:2582-2652). It takes as values what internal/merge may not import: the PR's stories (internal/storyprs, from pr-stories-go), the board's own repo name, BOARD_IN_REPO and the board prefix (frame-board-fields), and an ItemHLD lookup (internal/hld, from hld-go) through an interface it defines. grants-port wires them. It reads the PR's head, base and changed-file count (`gh pr view --json headRefOid,changedFiles,baseRefName`, which no helper story ports) through iface.CodeHost with a deadline, and the changed files with status through ci-gate-go-files' files-status mode. Protected and OwnRepo come from protected-paths-go, Contents from pr-contents-go, and the plan-PR rules from plan-pr-go. A pinned head or base that moved returns PR_MOVED (3) with `<head> <base>`. A PR touching a protected path is under no HLD. The board-file view is the head's epics over the board's, kept in memory, never a temp dir. A head file deleted in a plan PR puts it under none (:2627). Unexported package-level names start with prHLD: other stories add files to internal/merge at the same time.

**Done when:**
- `go test ./internal/merge/` passes, with cases: one story PR, two stories under two HLDs (none), a board PR, a plan PR (under its HLD), a moved head (3) and a moved base (3), one case per protected path from protected-paths-go's list, a PR touching hld/ that is no plan, an unlisted PR with a non-board file, a PR outside the board's repo, gh failing to list files (dies), a non-404 contents error (dies) and a plan PR deleting an epic (none). The PR body has FAILs from a worktree copy where the protected check is skipped for board PRs, where a moved head is not reported, and where the deleted-file return is skipped.
