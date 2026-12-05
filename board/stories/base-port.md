---
kind: code
status: blocked
epic: port-board-readers
risk: high
port: true
depends_on: [plugin-repo-go, merge-reader-fixtures, board-store, helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines]
needs: plugin-repo-go: the `_reader` entry and its form table; merge-reader-fixtures: the release fixtures that run base_for through merge --release; board-store and the helper epics (helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines): this epic is planned ahead of them, so every story waits until they land
touches: [internal/base/base.go, internal/base/base_test.go, cmd/swarm/base.go, cmd/swarm/base_test.go, cmd/swarm/reader_repodir.go, bin/ported/base, bin/ported/_base, bin/swarm.sh:base_for, bin/swarm.sh:repo_dir, bin/swarm.sh:base dispatch arm, docs/port/exit-codes.tsv:base, _base and _brief rows, tests/diff_fixtures_base.sh, tests/nopy_list.txt:fx_base_body line, tests/speed_list.txt:base_pick line]
estimate_lines: 300
easy: false
---

# swarm.sh base and _base run in Go, and bash's base_for and repo_dir run the binary

risk high and listed for the user: every build start runs base_for, and so do merge --release (bin/lib/merge.sh:3333) and stacked_child (:4137). Add internal/base: given base_branches and origin's ls-remote heads, the branch to use, or which of the die texts of bin/swarm.sh:558-577 applies. Git only through iface.Repo.Run with a deadline: ls-remote, fetch of `+refs/heads/<b>:refs/remotes/origin/<b>`, then `remote set-head origin --auto` and `symbolic-ref` when base_branches is empty. A listed branch that will not fetch stops it, never falling back. Also RepoDir: repo_dir's rule and texts (bin/swarm.sh:537-547), from the frame's project and SWARMDEV_CFG_repos_dir, with the project's .git checked through iface.Store. This is the one copy: bash repo_dir becomes one `binary_run _reader repo-dir` line (form in cmd/swarm/reader_repodir.go), so its callers across bin/ keep working. cmd/swarm/base.go: entries `base` (repo name, through RepoDir) and `_base` (repo dir). Markers bin/ported/base and bin/ported/_base; both names are in READ_ONLY_COMMANDS. bash base_for becomes one `binary_run _base` line; its awk goes. docs/port/exit-codes.tsv:17, :21 and :55 name the Go. Public fixture fx_base_pick in tests/diff_fixtures_base.sh runs `swarm.sh base <repo>` against a local bare origin: base_branches set and hit, set and missed, empty with a default branch, a fetch that fails, a bad repo name and a missing repo. Body fixture fx_base_body runs `_base` and `_reader repo-dir` on the binary directly, in config-port's pattern.

**Done when:**
- base_for and repo_dir in bin/swarm.sh are one binary_run line each, with no awk or git. tests/diff_base_test.sh and tests/build_test.sh pass. `tests/diff_run.sh --base origin/main HEAD` is clean for fx_base_pick, fx_base_body and merge-reader-fixtures' release fixtures. tests/nopy_list.txt has `fx_base_body python3 awk sed perl` and tests/nopy_test.sh passes. tests/speed_list.txt's `base_pick` line names fx_base_pick, and the speed job's rows are within bounds. The PR body has FAIL lines from a worktree copy with the Go falling back to the next listed branch when a fetch fails, and with RepoDir accepting a name with a /.
