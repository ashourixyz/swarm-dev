---
kind: code
status: blocked
epic: helpers-flow-reviews
port: true
depends_on: [flowq-py-time-text, helpers-shared, helpers-flow-queues]
needs: flowq-py-time-text (helpers-flow-queues, no PR yet): pyfmt's FromISO, NaiveAware, Timestamp, LocalDate and FromTimestamp, and pytext's Text, Lines and Strict. report.MergeTime, LocalDay, PRKey and eventsoutcome are on main; this epic is planned ahead of helpers-shared and helpers-flow-queues, so every story waits until both land; helpers-shared (the shared Go helpers) and helpers-flow-queues (the section runner, rows scene, BoardLog and the time and text rules): this epic is planned ahead of them, so every story waits until both land
touches: [internal/reviewers/codex.go, internal/reviewers/codex_test.go, internal/reviewers/testdata/codex.json]
estimate_lines: 220
easy: false
---

# Go that nothing runs yet: reviewers' merged-without-codex block, from events and rows alone

Needs Text and Lines from flowq-py-time-text. report.MergeTime, LocalDay, PRKey and eventsoutcome are on main. internal/reviewers/codex.go, as flow_reviewers.py:154-199: the codex-review runs by story from events.tsv's 5-field lines (codex= with slug=, else the slug a codex-<story> reap `timed out after` or incident `codex-limit:` or `codex-unreachable` line left pending on the same pane, ending in fallback when ok, else skipped); build_start from started, else the date's local midnight (strptime('%Y-%m-%d').astimezone()); each merged PR in the window by its merge's local day whose every run from its first build's start to its merge ended without codex reviewing, sorted by day and slug, or none. Its function takes the events text and rows and no CodeHost, so it can make no gh call; the go_check that shows it (docs/port/tests.tsv:137) is flowr-rv-switch's, over the whole section. A Go table pins each case to what python3 printed, recorded once into internal/reviewers/testdata/codex.json, so the test starts no python3 and outlives the .py; the PR shows that python3 run. Cases: tests/review_yield_test.sh's v to z, a run before the PR's first build, a pending slug on another pane, a merge near local midnight under TZ and an empty window. internal/reviewers is new, and flowr-rv-splits adds splits.go to it in the same wave. Two PRs that each add a name pass CI alone and break the build once both merge. So every package-level name codex.go and codex_test.go declare, exported or not, starts with codex or Codex. codex.go has no package comment, as splits.go holds it.


From the plan's codex review: the prefix rule covers ordinary package-level declarations. Test entry points keep Go's form, TestCodex...(t *testing.T), so go test finds them.

**Done when:**
- (1) The table test passes. (2) On a worktree copy without .git it goes red when a codex-review line with no codex= takes a pending slug from another pane, when a run before the PR's first build counts, and when a PR one run of which codex reviewed is listed. The PR quotes the FAIL lines. (3) Every package-level name in codex.go and codex_test.go starts with codex or Codex; the PR lists them. (4) gofmt -l . prints nothing, and go vet ./..., go test ./internal/layers/, go test ./... and scripts/select-tests.sh --run pass.
