---
kind: code
status: blocked
epic: helpers-flow-reviews
port: true
depends_on: [go-gh-cache-records, flowq-py-time-text, helpers-shared, helpers-flow-queues]
needs: go-gh-cache-records (helpers-shared-gh-cache, open PR https://github.com/ashourixyz/swarm-dev/pull/1249): ghcache's Cached, Pull and Commits. flowq-py-time-text (helpers-flow-queues, no PR yet): pyfmt's FromISO, NaiveAware, Timestamp, LocalDate and FromTimestamp, and pytext's Text, Lines and Strict. report.PRKey, GHSeconds, FetchSeconds and Findings and iface's Store, Repo and CodeHost are on main; this epic is planned ahead of helpers-shared and helpers-flow-queues, so every story waits until both land; helpers-shared (the shared Go helpers) and helpers-flow-queues (the section runner, rows scene, BoardLog and the time and text rules): this epic is planned ahead of them, so every story waits until both land
touches: [internal/reviewers/splits.go, internal/reviewers/splits_test.go, internal/reviewers/testdata/splits.json]
estimate_lines: 280
easy: false
---

# Go that nothing runs yet: reviewers' split block, its split-pr records, gh's epic and the board's parent

Needs Cached from go-gh-cache-records and Text and Strict from flowq-py-time-text. report.PRKey, GHSeconds, FetchSeconds and Findings and iface's Store, Repo and CodeHost are on main. A new rules package internal/reviewers, splits.go, as flow_reviewers.py:38-102:
- the records: <project>/.swarm/*/split-pr (Store.Glob), each its day and URL, read with errors=ignore, a record that does not split into two fields skipped;
- the split critic's and escaped split-gap rows, a split with no record dated by its first row;
- split_epic: `gh pr view <n> -R <repo> --json headRefName --jq .headRefName` through the CodeHost under report.GHSeconds, cached as head/<n> through ghcache.Cached; board/scope-<epic>, '' for another branch, none when gh fails;
- parent_of: the epic's parent: from its front matter on the board, or once it is gone from its last version in the board's git history, each git call through the Repo under report.FetchSeconds, where Python waits forever (a change on a hang only), output decoded as pytext.Strict does;
- the shown splits (--epic's or its parent's), the split table and the gh-could-not-name line.
Its test uses Store, Repo and CodeHost doubles that replay answers recorded once from flow_reviewers.py over temp trees into internal/reviewers/testdata/splits.json; the PR shows the recording run. Cases: tests/review_yield_test.sh's splits (a clean split, a parent's, a deleted child, gh failing, --since and --until edges) and a damaged record. internal/reviewers is new, and flowr-rv-codex adds codex.go to it in the same wave. Two PRs that each add a name pass CI alone and break the build once both merge. So every package-level name splits.go and splits_test.go declare, exported or not, starts with split or Split, as package sections' flow<Name> rule does. splits.go holds the package comment.


From the plan's codex review: the prefix rule covers ordinary package-level declarations. Test entry points keep Go's form, TestSplit...(t *testing.T), so go test finds them.

**Done when:**
- (1) The table test passes. (2) On a worktree copy without .git it goes red when a split with a record takes gh's epic over the record's, when parent_of reads a deleted epic from the board rather than its last version in git, when an escaped split-gap after --until is left out of its split, and when a git call goes out with no bound (the double sees Bound 0). The PR quotes the FAIL lines. (3) Every package-level name in splits.go and splits_test.go starts with split or Split; the PR lists them. (4) gofmt -l . prints nothing, and go vet ./..., go test ./internal/layers/, go test ./... and scripts/select-tests.sh --run pass.
