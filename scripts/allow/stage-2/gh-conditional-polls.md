---
story: gh-conditional-polls
pr: 1277
kind: fix
---

# wait-pr's CI reads send conditional requests

wait-pr's ci_gate head call now sets SWARM_GH_ETAG, so the gh shim makes each of its REST reads a conditional request.
The shim runs the real gh with `-i` appended, so it can read the ETag from the headers, and strips the headers before the caller sees the output.
The fixtures' gh stub prints no headers, so the shim passes its output through unchanged and keeps nothing: each command's stdout, stderr, exit and other files are the same in both trees.
Only the call lines differ: each of those reads ends in ` -i`, in the run's own call log and in the stub's gh.log.
merge_elsewhere reaches the same reads through merge's wait on the head it made by merging the base in.

## ci_gate_wait_pr_green file:<root>/gh.log

```diff
-api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/check-runs?per_page=100
-api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/status?per_page=100
-api repos/o/r/commits/refs/pull/7/merge
-api repos/o/r/contents/.github/workflows?ref=1111111111111111111111111111111111111111
+api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/check-runs?per_page=100 -i
+api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/status?per_page=100 -i
+api repos/o/r/commits/refs/pull/7/merge -i
+api repos/o/r/contents/.github/workflows?ref=1111111111111111111111111111111111111111 -i
```

DIFF ci_gate_wait_pr_green calls:fg
## ci_gate_wait_pr_green calls:fg

```diff
-gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/check-runs\?per_page=100
-gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/status\?per_page=100
-gh api repos/o/r/commits/refs/pull/7/merge
-gh api repos/o/r/contents/.github/workflows\?ref=1111111111111111111111111111111111111111
+gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/check-runs\?per_page=100 -i
+gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/status\?per_page=100 -i
+gh api repos/o/r/commits/refs/pull/7/merge -i
+gh api repos/o/r/contents/.github/workflows\?ref=1111111111111111111111111111111111111111 -i
```

## ci_gate_wait_pr_pending file:<root>/gh.log

```diff
-api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/check-runs?per_page=100
-api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/status?per_page=100
-api repos/o/r/commits/refs/pull/7/merge
-api repos/o/r/contents/.github/workflows?ref=1111111111111111111111111111111111111111
-api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/check-runs?per_page=100
-api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/status?per_page=100
+api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/check-runs?per_page=100 -i
+api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/status?per_page=100 -i
+api repos/o/r/commits/refs/pull/7/merge -i
+api repos/o/r/contents/.github/workflows?ref=1111111111111111111111111111111111111111 -i
+api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/check-runs?per_page=100 -i
+api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/status?per_page=100 -i
```

DIFF ci_gate_wait_pr_pending calls:fg
## ci_gate_wait_pr_pending calls:fg

```diff
-gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/check-runs\?per_page=100
-gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/status\?per_page=100
-gh api repos/o/r/commits/refs/pull/7/merge
-gh api repos/o/r/contents/.github/workflows\?ref=1111111111111111111111111111111111111111
-gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/check-runs\?per_page=100
-gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/status\?per_page=100
+gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/check-runs\?per_page=100 -i
+gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/status\?per_page=100 -i
+gh api repos/o/r/commits/refs/pull/7/merge -i
+gh api repos/o/r/contents/.github/workflows\?ref=1111111111111111111111111111111111111111 -i
+gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/check-runs\?per_page=100 -i
+gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/status\?per_page=100 -i
```

## merge_elsewhere file:<root>/gh.log

```diff
-api --paginate repos/o/r/commits/3333333333333333333333333333333333333333/check-runs?per_page=100
-api --paginate repos/o/r/commits/3333333333333333333333333333333333333333/status?per_page=100
-api repos/o/r/commits/refs/pull/7/merge
-api repos/o/r/contents/.github/workflows?ref=3333333333333333333333333333333333333333
-api -H Accept: application/vnd.github.raw repos/o/r/contents/.github/workflows/ci.yml?ref=3333333333333333333333333333333333333333
-api --paginate repos/o/r/actions/workflows?per_page=100
-api repos/o/r/compare/main...3333333333333333333333333333333333333333
+api --paginate repos/o/r/commits/3333333333333333333333333333333333333333/check-runs?per_page=100 -i
+api --paginate repos/o/r/commits/3333333333333333333333333333333333333333/status?per_page=100 -i
+api repos/o/r/commits/refs/pull/7/merge -i
+api repos/o/r/contents/.github/workflows?ref=3333333333333333333333333333333333333333 -i
+api -H Accept: application/vnd.github.raw repos/o/r/contents/.github/workflows/ci.yml?ref=3333333333333333333333333333333333333333 -i
+api --paginate repos/o/r/actions/workflows?per_page=100 -i
+api repos/o/r/compare/main...3333333333333333333333333333333333333333 -i
```

DIFF merge_elsewhere calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh pr view 7 --repo o/r --json headRefOid\,mergeable\,baseRefName\,state\,changedFiles\,headRefName -q \[.headRefOid\,\ .mergeable\,\ .baseRefName\,\ .state\,\ \(.changedFiles\ \|\ tostring\)\,\ .headRefName\]\ \|\ join\(\"\ \"\)
## merge_elsewhere calls:[bash <tree>/bin/swarm.sh merge https://github.com/o/r/pull/7] gh pr view 7 --repo o/r --json headRefOid\,mergeable\,baseRefName\,state\,changedFiles\,headRefName -q \[.headRefOid\,\ .mergeable\,\ .baseRefName\,\ .state\,\ \(.changedFiles\ \|\ tostring\)\,\ .headRefName\]\ \|\ join\(\"\ \"\)

```diff
-gh api --paginate repos/o/r/commits/3333333333333333333333333333333333333333/check-runs\?per_page=100
-gh api --paginate repos/o/r/commits/3333333333333333333333333333333333333333/status\?per_page=100
-gh api repos/o/r/commits/refs/pull/7/merge
-gh api repos/o/r/contents/.github/workflows\?ref=3333333333333333333333333333333333333333
-gh api -H Accept:\ application/vnd.github.raw repos/o/r/contents/.github/workflows/ci.yml\?ref=3333333333333333333333333333333333333333
-gh api --paginate repos/o/r/actions/workflows\?per_page=100
-gh api repos/o/r/compare/main...3333333333333333333333333333333333333333
+gh api --paginate repos/o/r/commits/3333333333333333333333333333333333333333/check-runs\?per_page=100 -i
+gh api --paginate repos/o/r/commits/3333333333333333333333333333333333333333/status\?per_page=100 -i
+gh api repos/o/r/commits/refs/pull/7/merge -i
+gh api repos/o/r/contents/.github/workflows\?ref=3333333333333333333333333333333333333333 -i
+gh api -H Accept:\ application/vnd.github.raw repos/o/r/contents/.github/workflows/ci.yml\?ref=3333333333333333333333333333333333333333 -i
+gh api --paginate repos/o/r/actions/workflows\?per_page=100 -i
+gh api repos/o/r/compare/main...3333333333333333333333333333333333333333 -i
```
