---
story: red-scan-switch
kind: stage
---

# The red scan's entries get body fixtures

red-scan-switch moves ci_red_scan and review_red_scan to the binary's _ci-red-scan and _review-red-scan (cmd/swarm/red_scan.go), and adds two body fixtures for tests/nopy_test.sh, fx_ci_red_scan_body and fx_review_red_scan_body (tests/diff_fixtures_red_scan.sh), which run each entry straight on one red head.
A tree with no marker for the entry prints the done line alone and makes no call, so against a tree from before the switch each body adds the scan's gh and herdr calls and the files the stubs write for them.
The scans through wait-pr and watch (fx_wait_pr_red_scan, fx_watch_red_head) do not change.

## ci_red_scan_body files

```diff
^
+written <root>/fx/1111111111111111111111111111111111111111.checks.n
+written <root>/fx/1111111111111111111111111111111111111111.status.n
+written <root>/gh.log
```

## ci_red_scan_body file:<root>/fx/1111111111111111111111111111111111111111.checks.n

```diff
^
+1
```

## ci_red_scan_body file:<root>/fx/1111111111111111111111111111111111111111.status.n

```diff
^
+1
```

## ci_red_scan_body file:<root>/gh.log

```diff
^
+api repos/o/r/commits/1111111111111111111111111111111111111111 --jq .commit.committer.date
+api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/check-runs?per_page=100
+api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/status?per_page=100
```

## ci_red_scan_body calls:fg

```diff
^
+gh api repos/o/r/commits/1111111111111111111111111111111111111111 --jq .commit.committer.date
+gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/check-runs\?per_page=100
+gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/status\?per_page=100
```

## review_red_scan_body files

```diff
^
+written <root>/agents.log
+written <root>/fx/1111111111111111111111111111111111111111.checks.n
+written <root>/fx/1111111111111111111111111111111111111111.status.n
+written <root>/gh.log
```

## review_red_scan_body file:<root>/agents.log

```diff
^
+agent list
```

## review_red_scan_body file:<root>/fx/1111111111111111111111111111111111111111.checks.n

```diff
^
+1
```

## review_red_scan_body file:<root>/fx/1111111111111111111111111111111111111111.status.n

```diff
^
+1
```

## review_red_scan_body file:<root>/gh.log

```diff
^
+pr view https://github.com/o/r/pull/7 --repo o/r --json headRefOid
+repo view <root>/origin.git --json nameWithOwner
+api repos/o/r/commits/1111111111111111111111111111111111111111 --jq .commit.committer.date
+api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/check-runs?per_page=100
+api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/status?per_page=100
```

## review_red_scan_body calls:fg

```diff
^
+herdr agent list
+gh pr view https://github.com/o/r/pull/7 --repo o/r --json headRefOid -q .headRefOid
+gh repo view <root>/origin.git --json nameWithOwner -q .nameWithOwner
+gh api repos/o/r/commits/1111111111111111111111111111111111111111 --jq .commit.committer.date
+gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/check-runs\?per_page=100
+gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/status\?per_page=100
```
