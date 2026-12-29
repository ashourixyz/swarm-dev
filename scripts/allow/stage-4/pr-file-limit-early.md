---
story: pr-file-limit-early
kind: stage
---

# review-agent reads the PR's changed file count with its head

review-agent, `--next` and `--recheck` refuse a PR of more files than `swarm.sh merge` can read.
The count comes from the `gh pr view` that already read the head, so that one call names `changedFiles` too.
No fixture's PR is over the limit, so what each prints, writes and exits with is as before.

## clash_review_agent calls:fg

```diff
-gh pr view https://github.com/o/proj/pull/7 --json headRefOid --jq .headRefOid
+gh pr view https://github.com/o/proj/pull/7 --json headRefOid\,changedFiles --jq .headRefOid\ +\ \"\ \"\ +\ \(.changedFiles\ \|\ tostring\)
```

## login_review_running calls:fg

```diff
-gh pr view https://github.com/o/svc/pull/1 --json headRefOid --jq .headRefOid
+gh pr view https://github.com/o/svc/pull/1 --json headRefOid\,changedFiles --jq .headRefOid\ +\ \"\ \"\ +\ \(.changedFiles\ \|\ tostring\)
```

## review_next_followed calls:fg

```diff
-gh pr view https://github.com/o/proj/pull/7 --json headRefOid --jq .headRefOid
-gh pr view https://github.com/o/proj/pull/7 --json headRefOid --jq .headRefOid
+gh pr view https://github.com/o/proj/pull/7 --json headRefOid\,changedFiles --jq .headRefOid\ +\ \"\ \"\ +\ \(.changedFiles\ \|\ tostring\)
+gh pr view https://github.com/o/proj/pull/7 --json headRefOid\,changedFiles --jq .headRefOid\ +\ \"\ \"\ +\ \(.changedFiles\ \|\ tostring\)
```

## review_recheck_body file:<root>/gh.log

```diff
-pr view https://github.com/o/r/pull/7 --json headRefOid
+pr view https://github.com/o/r/pull/7 --json headRefOid,changedFiles
```

## review_recheck_body calls:fg

```diff
-gh pr view https://github.com/o/r/pull/7 --json headRefOid --jq .headRefOid
+gh pr view https://github.com/o/r/pull/7 --json headRefOid\,changedFiles --jq .headRefOid\ +\ \"\ \"\ +\ \(.changedFiles\ \|\ tostring\)
```

## review_recheck_refusals file:<root>/gh.log

```diff
-pr view https://github.com/o/r/pull/7 --json headRefOid
-pr view https://github.com/o/r/pull/7 --json headRefOid
+pr view https://github.com/o/r/pull/7 --json headRefOid,changedFiles
+pr view https://github.com/o/r/pull/7 --json headRefOid,changedFiles
```

## review_recheck_refusals calls:fg

```diff
^
 herdr agent list
-gh pr view https://github.com/o/r/pull/7 --json headRefOid --jq .headRefOid
+gh pr view https://github.com/o/r/pull/7 --json headRefOid\,changedFiles --jq .headRefOid\ +\ \"\ \"\ +\ \(.changedFiles\ \|\ tostring\)
```

```diff
-gh pr view https://github.com/o/r/pull/7 --json headRefOid --jq .headRefOid
+gh pr view https://github.com/o/r/pull/7 --json headRefOid\,changedFiles --jq .headRefOid\ +\ \"\ \"\ +\ \(.changedFiles\ \|\ tostring\)
```

## review_start_failed_body calls:fg

```diff
^
-gh pr view https://github.com/o/proj/pull/7 --json headRefOid --jq .headRefOid
+gh pr view https://github.com/o/proj/pull/7 --json headRefOid\,changedFiles --jq .headRefOid\ +\ \"\ \"\ +\ \(.changedFiles\ \|\ tostring\)
```

```diff
-gh pr view https://github.com/o/proj/pull/7 --json headRefOid --jq .headRefOid
+gh pr view https://github.com/o/proj/pull/7 --json headRefOid\,changedFiles --jq .headRefOid\ +\ \"\ \"\ +\ \(.changedFiles\ \|\ tostring\)
```

## start_review_agent calls:fg

```diff
-gh pr view https://github.com/o/proj/pull/7 --json headRefOid --jq .headRefOid
+gh pr view https://github.com/o/proj/pull/7 --json headRefOid\,changedFiles --jq .headRefOid\ +\ \"\ \"\ +\ \(.changedFiles\ \|\ tostring\)
```

## ci_gate_recheck file:<root>/gh.log

```diff
-pr view https://github.com/o/r/pull/7 --json headRefOid
+pr view https://github.com/o/r/pull/7 --json headRefOid,changedFiles
```

## ci_gate_recheck calls:fg

```diff
-gh pr view https://github.com/o/r/pull/7 --json headRefOid --jq .headRefOid
+gh pr view https://github.com/o/r/pull/7 --json headRefOid\,changedFiles --jq .headRefOid\ +\ \"\ \"\ +\ \(.changedFiles\ \|\ tostring\)
```

## clash_review_agent_apart calls:fg

```diff
-gh pr view https://github.com/o/proj/pull/7 --json headRefOid --jq .headRefOid
+gh pr view https://github.com/o/proj/pull/7 --json headRefOid\,changedFiles --jq .headRefOid\ +\ \"\ \"\ +\ \(.changedFiles\ \|\ tostring\)
```

## review_next_refusals calls:fg

```diff
 herdr agent list
 herdr agent list
-gh pr view https://github.com/o/proj/pull/7 --json headRefOid --jq .headRefOid
+gh pr view https://github.com/o/proj/pull/7 --json headRefOid\,changedFiles --jq .headRefOid\ +\ \"\ \"\ +\ \(.changedFiles\ \|\ tostring\)
```

```diff
-gh pr view https://github.com/o/proj/pull/7 --json headRefOid --jq .headRefOid
+gh pr view https://github.com/o/proj/pull/7 --json headRefOid\,changedFiles --jq .headRefOid\ +\ \"\ \"\ +\ \(.changedFiles\ \|\ tostring\)
```

## review_recheck_pass file:<root>/gh.log

```diff
-pr view https://github.com/o/r/pull/7 --json headRefOid
+pr view https://github.com/o/r/pull/7 --json headRefOid,changedFiles
```

## review_recheck_pass calls:fg

```diff
-gh pr view https://github.com/o/r/pull/7 --json headRefOid --jq .headRefOid
+gh pr view https://github.com/o/r/pull/7 --json headRefOid\,changedFiles --jq .headRefOid\ +\ \"\ \"\ +\ \(.changedFiles\ \|\ tostring\)
```

## review_start_body calls:fg

```diff
-gh pr view https://github.com/o/proj/pull/7 --json headRefOid --jq .headRefOid
+gh pr view https://github.com/o/proj/pull/7 --json headRefOid\,changedFiles --jq .headRefOid\ +\ \"\ \"\ +\ \(.changedFiles\ \|\ tostring\)
```

## review_start_retry calls:fg

```diff
-gh pr view https://github.com/o/proj/pull/7 --json headRefOid --jq .headRefOid
+gh pr view https://github.com/o/proj/pull/7 --json headRefOid\,changedFiles --jq .headRefOid\ +\ \"\ \"\ +\ \(.changedFiles\ \|\ tostring\)
```

## login_review_auth calls:fg

```diff
-gh pr view https://github.com/o/svc/pull/1 --json headRefOid --jq .headRefOid
+gh pr view https://github.com/o/svc/pull/1 --json headRefOid\,changedFiles --jq .headRefOid\ +\ \"\ \"\ +\ \(.changedFiles\ \|\ tostring\)
```

## review_next_body calls:fg

```diff
-gh pr view https://github.com/o/proj/pull/7 --json headRefOid --jq .headRefOid
+gh pr view https://github.com/o/proj/pull/7 --json headRefOid\,changedFiles --jq .headRefOid\ +\ \"\ \"\ +\ \(.changedFiles\ \|\ tostring\)
```

## review_next_round2 calls:fg

```diff
-gh pr view https://github.com/o/proj/pull/7 --json headRefOid --jq .headRefOid
+gh pr view https://github.com/o/proj/pull/7 --json headRefOid\,changedFiles --jq .headRefOid\ +\ \"\ \"\ +\ \(.changedFiles\ \|\ tostring\)
```

## review_recheck_red file:<root>/gh.log

```diff
-pr view https://github.com/o/r/pull/7 --json headRefOid
+pr view https://github.com/o/r/pull/7 --json headRefOid,changedFiles
```

## review_recheck_red calls:fg

```diff
-gh pr view https://github.com/o/r/pull/7 --json headRefOid --jq .headRefOid
+gh pr view https://github.com/o/r/pull/7 --json headRefOid\,changedFiles --jq .headRefOid\ +\ \"\ \"\ +\ \(.changedFiles\ \|\ tostring\)
```

## review_start_dies calls:fg

```diff
-gh pr view https://github.com/o/proj/pull/7 --json headRefOid --jq .headRefOid
+gh pr view https://github.com/o/proj/pull/7 --json headRefOid\,changedFiles --jq .headRefOid\ +\ \"\ \"\ +\ \(.changedFiles\ \|\ tostring\)
```

## review_start_unclear calls:fg

```diff
-gh pr view https://github.com/o/proj/pull/7 --json headRefOid --jq .headRefOid
+gh pr view https://github.com/o/proj/pull/7 --json headRefOid\,changedFiles --jq .headRefOid\ +\ \"\ \"\ +\ \(.changedFiles\ \|\ tostring\)
```

