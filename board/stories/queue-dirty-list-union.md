---
kind: code
status: later
depends_on: []
estimate_lines: 150
easy: false
fix: true
---

# queue-dirty-list-union, filed by the v0.49.0 retro

`swarm.sh merge` keeps both sides of a list-file conflict only on GitHub's 422. A queued PR that GitHub reads as DIRTY is refused for its builder, even when every conflict is in a `docs/port/*.tsv` file, `tests/nopy_list.txt`, `tests/speed_list.txt` or `scripts/test-map.tsv`. That cost #2533 a merge try and sent port-frame's PRs back to their builders again and again. On the DIRTY path, merge runs the same list-file resolve before it refuses, and enqueues the new head. Tests in internal/merge and a differential fixture hold it.

Filed `later` by the v0.49.0 retro (board/retros/v0.49.0.md), so it adds no load during the release. Under the user's grant of 2026-12-26/27 to start later stories, the lead sets it ready after v0.49.0. Before building, the builder writes the exact `touches` entries, and the lead updates them in a board PR.

**Done when:** the behaviour above holds in a test that fails without the change. The PR quotes that FAIL line from a worktree copy without .git. gofmt -l . prints nothing, and go vet ./..., errcheck, go test ./... and scripts/select-tests.sh --run pass.
