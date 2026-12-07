---
kind: code
status: blocked
epic: port-close
risk: high
port: true
depends_on: [state-writer-switch, readers-exit, port-agent-starts]
needs: state-writer-switch: frontmatter.Set live as the one board-state writer; the epics this one waits on (readers-exit, port-agent-starts): this epic is planned ahead of them, so every story waits until they land
touches: [internal/clearbuild/clear.go, internal/clearbuild/clear_test.go, scripts/test-map.tsv:internal/clearbuild row]
estimate_lines: 250
easy: false
---

# Go that nothing runs yet: clear_build

Needs state-writer-switch's frontmatter.Set as the one writer of board state. risk high: it deletes branches on origin, closes PRs unmerged and removes worktrees. New rules package internal/clearbuild: Clear is clear_build (lifecycle.sh:1782-1823), rule for rule, with the story's repo dir and worktree path as arguments: its caller resolves them (close-clear-wire, through `_fm-gone` for a story a pull took off the board), so this reads no front matter. Steps: worktree remove --force, prune, branch -D; each PR the list names whose state is OPEN closed with its comment, in one gh pr close <url> --comment call, as bash does (:1803-1806); story/<slug> deleted on origin only when ls-remote finds it (:1807); every dropped: line with its head SHA, only under drop; every stderr line; held_by and prs cleared in one Set call, and kept in another (:1818-1820). git through iface.Repo.Run with Bound CLEAR_GIT_SECONDS (300 s) on each call; bash gives these no bound, and a cut prints that step's stderr line while the rest run, as a failed step does. gh through iface.CodeHost.Run under context.WithTimeout made in the function, a cut read as a failed close.

**Done when:**
- (1) go test ./internal/clearbuild/ passes with cases from the bash's recorded outputs on real git repos in a temp dir: a clear with drop printing every dropped: line; each step failing on stderr while the rest run; a git step cut at its bound; a held child losing its hold. (2) On a worktree copy without .git, each break goes red: a MERGED or CLOSED PR in the list closed; origin's branch deleted when ls-remote did not find it; a dropped: line printed without drop; held_by cleared in a separate Set from prs. The PR quotes the FAIL lines. (3) gofmt, go vet and go test ./internal/layers/ pass.
