---
kind: code
status: blocked
epic: helpers-flow-reviews
port: true
depends_on: [helpers-shared, helpers-flow-queues]
needs: Nothing unmerged beyond what main has. report.Git's QuietGit and GitFetch and iface.Repo are on main; this epic is planned ahead of helpers-shared and helpers-flow-queues, so every story waits until both land; helpers-shared (the shared Go helpers) and helpers-flow-queues (the section runner, rows scene, BoardLog and the time and text rules): this epic is planned ahead of them, so every story waits until both land
touches: [internal/mergeins/git.go, internal/mergeins/git_test.go, internal/mergeins/testdata/git.json]
estimate_lines: 280
easy: false
---

# Go that nothing runs yet: merge_ins' git reads of one merge-in

Needs nothing unmerged: report.Git (QuietGit, GitFetch) and iface.Repo are on main (internal/report/git.go). A new rules package internal/mergeins, git.go, as flow_merge_ins.py:26-113, every git call through report.Git with its bound and no prompt:
- Origin: owner/repo of a root's origin on github.com, lowercase, else '';
- BaseMerge: outcomes' base_merge rule on a commit headline;
- Missing: why a sha is not in a root, fetching refs/pull/<n>/head from origin once per PR first (the `merge ins: fetched` note), and never from an origin that is not the PR's repo;
- Cause: conflict, behind, neither or unread for one merge-in, with its files and why: two parents or unread; merge-tree exit 1 is conflict with its files; a clean merge whose tree differs is conflict only on the paths the PR changes against the base, the first failing diff leaving it unread; then merge-base --is-ancestor.
Its test drives it through a Repo double that replays git answers recorded once from flow_merge_ins.py's functions over temp repos into internal/mergeins/testdata/git.json, so it starts no git and no python3; the PR shows the recording run. Cases: a conflict, a hand fix on the PR's path, another strategy's clean merge, behind, neither, a one-parent merge, a sha that needs the fetch, a fetch that fails, a fork's origin and a diff that times out.

**Done when:**
- (1) The table test passes. (2) On a worktree copy without .git it goes red when merge-tree's exit 1 reads as clean, when a PR's head is fetched twice, when a hand fix off the PR's paths counts as conflict, and when a call goes out with no bound (the double sees Bound 0). The PR quotes the FAIL lines. (3) gofmt -l . prints nothing, and go vet ./..., go test ./internal/layers/, go test ./... and scripts/select-tests.sh --run pass.
