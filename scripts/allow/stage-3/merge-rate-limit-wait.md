---
story: merge-rate-limit-wait
kind: fix
---

# The merge queue's wait sits out a spent GraphQL budget

queued.cases gains a case where the PR read fails on a spent GraphQL budget, `gh api rate_limit` shows a reset that has already passed, and the next read finds the PR merged.
The base's binary counts that read as failed and makes no budget read, so it fails the case on its stderr line and gh calls.
The head waits, prints the wait line and passes every case.

## ci_gate_cases_2_body stdout

```diff
-     1d0
-     < rate limited: GitHub's GraphQL budget resets at <time>; #12 stays queued with auto-merge on, and a push is seen only after the wait; waiting until then
-     2d1
-     < api rate_limit
-FAIL binary tests/ci_gate_cases/queued.cases: a read on a spent GraphQL budget waits for its reset, which has already passed, with the PR left queued; the next read merges it (0): stderr, gh calls not as wanted (< want, > got)
+ok   binary tests/ci_gate_cases/queued.cases: a read on a spent GraphQL budget waits for its reset, which has already passed, with the PR left queued; the next read merges it (0)
```

```diff
-38 case(s) on the binary, 1 failure(s)
+38 case(s) on the binary, 0 failure(s)
+every case passed on the binary
```

## ci_gate_cases_2_body exit

```diff
-1
+0
```
