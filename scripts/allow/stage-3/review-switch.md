---
story: review-switch
kind: stage
---

# review runs in Go

swarm.sh review now runs in the binary (cmd/swarm/review.go), and mark_review's bash is gone.
Every review fixture prints, exits and writes what it did; only where its gh reads are placed differs.

- review_head, review_decline and review_held: bash's review_heads ran each `gh pr list` and `gh pr view` of review --head through within, whose perl forks gh into a process group of its own, and the run placed those reads in a background step.
  The binary's Heads runs them itself, in a process group of its own that its bound kills, so the same reads, in the same order, are on calls:fg now.
  The threads' graphql read and ci_gate's reads were the binary's on both trees, and stay where they were.
  review_body runs the binary's review alone on a tree with bin/ported/review, and mark_review on one without, and is the same on both.
- review needs no hunk: none of its steps passes --head, so it makes none of those reads, and it is the same on both trees.
  review_held holds its two --head steps, the held review and the pass that follows it, and its hunks move each step's two reads.
- ci_gate_review_head and the five dropped_review_head fixtures run review --head on one PR whose head moved by merges of the base. bash's within put each of its `gh pr list` and `gh pr view` reads in a background step of its own; the binary makes the same three reads first on calls:fg, before ci_gate's.

## review_head calls:[background calls (FX_STEPS=one)] gh pr list --repo o/r --head story/at --state open --json url

```diff
-gh pr list --repo o/r --head story/at --state open --json url
-gh pr view 7 --repo o/r --json headRefOid
-gh pr list --repo o/r --head story/accepted --state open --json url
-gh pr view 7 --repo o/r --json headRefOid
-gh pr view 7 --repo o/r --json baseRefName\,changedFiles
-gh pr list --repo o/r --head story/carried --state open --json url
-gh pr view 7 --repo o/r --json headRefOid
-gh pr view 7 --repo o/r --json baseRefName\,changedFiles
-gh pr list --repo o/r --head story/red --state open --json url
-gh pr view 7 --repo o/r --json headRefOid
-gh pr view 7 --repo o/r --json baseRefName\,changedFiles
-gh pr list --repo o/r --head story/moved --state open --json url
-gh pr view 7 --repo o/r --json headRefOid
-gh pr view 7 --repo o/r --json baseRefName\,changedFiles
-gh pr list --repo o/r --head story/two --state open --json url
-gh pr list --repo old/r --head story/owner --state open --json url
-gh pr view 7 --repo old/r --json headRefOid
-gh pr list --repo o/r --head story/thread --state open --json url
-gh pr view 7 --repo o/r --json headRefOid
-gh pr list --repo o/r --head story/unread --state open --json url
-gh pr view 7 --repo o/r --json headRefOid
```

## review_head calls:fg

```diff
^
+gh pr list --repo o/r --head story/at --state open --json url
+gh pr view 7 --repo o/r --json headRefOid
```

```diff
 gh pr view 7 --repo o/r --json headRefOid
 gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=o -f name=r -F number=7
+gh pr list --repo o/r --head story/accepted --state open --json url
+gh pr view 7 --repo o/r --json headRefOid
+gh pr view 7 --repo o/r --json baseRefName\,changedFiles
```

```diff
 gh api repos/o/r/contents/.github/workflows\?ref=ec3683ba4181edcfa8bf0733805424e4124328c5
 gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=o -f name=r -F number=7
+gh pr list --repo o/r --head story/carried --state open --json url
+gh pr view 7 --repo o/r --json headRefOid
+gh pr view 7 --repo o/r --json baseRefName\,changedFiles
```

```diff
 gh api repos/o/r/contents/.github/workflows\?ref=eec0b8eac82c2f93d49ec8c6253b04833904447e
 gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=o -f name=r -F number=7
+gh pr list --repo o/r --head story/red --state open --json url
+gh pr view 7 --repo o/r --json headRefOid
+gh pr view 7 --repo o/r --json baseRefName\,changedFiles
```

```diff
 gh api --paginate repos/o/r/commits/cc9a50a0cd8d4ed378a60ee79d921f4eb723c58a/status\?per_page=100
+gh pr list --repo o/r --head story/moved --state open --json url
+gh pr view 7 --repo o/r --json headRefOid
+gh pr view 7 --repo o/r --json baseRefName\,changedFiles
+gh pr list --repo o/r --head story/two --state open --json url
+gh pr list --repo old/r --head story/owner --state open --json url
```

```diff
 gh repo view old/r --json nameWithOwner --jq .nameWithOwner
+gh pr view 7 --repo old/r --json headRefOid
```

```diff
 gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=old -f name=r -F number=7
+gh pr list --repo o/r --head story/thread --state open --json url
+gh pr view 7 --repo o/r --json headRefOid
```

```diff
 gh pr list --repo o/r --head story/thread --state open --json url
 gh pr view 7 --repo o/r --json headRefOid
 gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=o -f name=r -F number=7
+gh pr list --repo o/r --head story/unread --state open --json url
+gh pr view 7 --repo o/r --json headRefOid
```

## review_decline calls:[background calls (FX_STEPS=one)] gh pr list --repo o/r --head story/d --state open --json url

```diff
-gh pr list --repo o/r --head story/d --state open --json url
-gh pr view 7 --repo o/r --json headRefOid
```

## review_decline calls:fg

```diff
^
+gh pr list --repo o/r --head story/d --state open --json url
+gh pr view 7 --repo o/r --json headRefOid
```

## review_held calls:[background calls (FX_STEPS=one)] gh pr list --repo o/r --head story/hh --state open --json url

```diff
-gh pr list --repo o/r --head story/hh --state open --json url
-gh pr view 7 --repo o/r --json headRefOid
-gh pr list --repo o/r --head story/hh --state open --json url
-gh pr view 7 --repo o/r --json headRefOid
```

## review_held calls:fg

```diff
^
+gh pr list --repo o/r --head story/hh --state open --json url
+gh pr view 7 --repo o/r --json headRefOid
```

```diff
 gh pr view 7 --repo o/r --json headRefOid
 gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=o -f name=r -F number=7
+gh pr list --repo o/r --head story/hh --state open --json url
+gh pr view 7 --repo o/r --json headRefOid
```


## ci_gate_review_head calls:[bash <tree>/bin/swarm.sh review s --head 5b339be68bc99d2205e84e7fd9d9c547b3821147 https://github.com/o/r/pull/7] gh pr list --repo o/r --head story/s --state open --json url

```diff
-gh pr list --repo o/r --head story/s --state open --json url
```

## ci_gate_review_head calls:[bash <tree>/bin/swarm.sh review s --head 5b339be68bc99d2205e84e7fd9d9c547b3821147 https://github.com/o/r/pull/7] gh pr view 7 --repo o/r --json baseRefName\,changedFiles

```diff
-gh pr view 7 --repo o/r --json baseRefName\,changedFiles
```

## ci_gate_review_head calls:[bash <tree>/bin/swarm.sh review s --head 5b339be68bc99d2205e84e7fd9d9c547b3821147 https://github.com/o/r/pull/7] gh pr view 7 --repo o/r --json headRefOid

```diff
-gh pr view 7 --repo o/r --json headRefOid
```

## ci_gate_review_head calls:fg

```diff
^
+gh pr list --repo o/r --head story/s --state open --json url
+gh pr view 7 --repo o/r --json headRefOid
+gh pr view 7 --repo o/r --json baseRefName\,changedFiles
```

## dropped_review_head_clean calls:[bash <tree>/bin/swarm.sh review s --head 372e272368b2a761155a1d46a189547780e19693 https://github.com/o/r/pull/7] gh pr list --repo o/r --head story/s --state open --json url

```diff
-gh pr list --repo o/r --head story/s --state open --json url
```

## dropped_review_head_clean calls:[bash <tree>/bin/swarm.sh review s --head 372e272368b2a761155a1d46a189547780e19693 https://github.com/o/r/pull/7] gh pr view 7 --repo o/r --json baseRefName\,changedFiles

```diff
-gh pr view 7 --repo o/r --json baseRefName\,changedFiles
```

## dropped_review_head_clean calls:[bash <tree>/bin/swarm.sh review s --head 372e272368b2a761155a1d46a189547780e19693 https://github.com/o/r/pull/7] gh pr view 7 --repo o/r --json headRefOid

```diff
-gh pr view 7 --repo o/r --json headRefOid
```

## dropped_review_head_clean calls:fg

```diff
^
+gh pr list --repo o/r --head story/s --state open --json url
+gh pr view 7 --repo o/r --json headRefOid
+gh pr view 7 --repo o/r --json baseRefName\,changedFiles
```

## dropped_review_head_carried calls:[bash <tree>/bin/swarm.sh review s --head 29bca9d346df074b69baa153563d68e1379a0c7c https://github.com/o/r/pull/7] gh pr list --repo o/r --head story/s --state open --json url

```diff
-gh pr list --repo o/r --head story/s --state open --json url
```

## dropped_review_head_carried calls:[bash <tree>/bin/swarm.sh review s --head 29bca9d346df074b69baa153563d68e1379a0c7c https://github.com/o/r/pull/7] gh pr view 7 --repo o/r --json baseRefName\,changedFiles

```diff
-gh pr view 7 --repo o/r --json baseRefName\,changedFiles
```

## dropped_review_head_carried calls:[bash <tree>/bin/swarm.sh review s --head 29bca9d346df074b69baa153563d68e1379a0c7c https://github.com/o/r/pull/7] gh pr view 7 --repo o/r --json headRefOid

```diff
-gh pr view 7 --repo o/r --json headRefOid
```

## dropped_review_head_carried calls:fg

```diff
^
+gh pr list --repo o/r --head story/s --state open --json url
+gh pr view 7 --repo o/r --json headRefOid
+gh pr view 7 --repo o/r --json baseRefName\,changedFiles
```

## dropped_review_head_own calls:[bash <tree>/bin/swarm.sh review s --head 212b32e1c96c5c0d242ff53c6a6a40e255c94882 https://github.com/o/r/pull/7] gh pr list --repo o/r --head story/s --state open --json url

```diff
-gh pr list --repo o/r --head story/s --state open --json url
```

## dropped_review_head_own calls:[bash <tree>/bin/swarm.sh review s --head 212b32e1c96c5c0d242ff53c6a6a40e255c94882 https://github.com/o/r/pull/7] gh pr view 7 --repo o/r --json baseRefName\,changedFiles

```diff
-gh pr view 7 --repo o/r --json baseRefName\,changedFiles
```

## dropped_review_head_own calls:[bash <tree>/bin/swarm.sh review s --head 212b32e1c96c5c0d242ff53c6a6a40e255c94882 https://github.com/o/r/pull/7] gh pr view 7 --repo o/r --json headRefOid

```diff
-gh pr view 7 --repo o/r --json headRefOid
```

## dropped_review_head_own calls:fg

```diff
^
+gh pr list --repo o/r --head story/s --state open --json url
+gh pr view 7 --repo o/r --json headRefOid
+gh pr view 7 --repo o/r --json baseRefName\,changedFiles
```

## dropped_review_head_space_clean calls:[bash <tree>/bin/swarm.sh review s --head 372e272368b2a761155a1d46a189547780e19693 https://github.com/o/r/pull/7] gh pr list --repo o/r --head story/s --state open --json url

```diff
-gh pr list --repo o/r --head story/s --state open --json url
```

## dropped_review_head_space_clean calls:[bash <tree>/bin/swarm.sh review s --head 372e272368b2a761155a1d46a189547780e19693 https://github.com/o/r/pull/7] gh pr view 7 --repo o/r --json baseRefName\,changedFiles

```diff
-gh pr view 7 --repo o/r --json baseRefName\,changedFiles
```

## dropped_review_head_space_clean calls:[bash <tree>/bin/swarm.sh review s --head 372e272368b2a761155a1d46a189547780e19693 https://github.com/o/r/pull/7] gh pr view 7 --repo o/r --json headRefOid

```diff
-gh pr view 7 --repo o/r --json headRefOid
```

## dropped_review_head_space_clean calls:fg

```diff
^
+gh pr list --repo o/r --head story/s --state open --json url
+gh pr view 7 --repo o/r --json headRefOid
+gh pr view 7 --repo o/r --json baseRefName\,changedFiles
```

## dropped_review_head_space_own calls:[bash <tree>/bin/swarm.sh review s --head 212b32e1c96c5c0d242ff53c6a6a40e255c94882 https://github.com/o/r/pull/7] gh pr list --repo o/r --head story/s --state open --json url

```diff
-gh pr list --repo o/r --head story/s --state open --json url
```

## dropped_review_head_space_own calls:[bash <tree>/bin/swarm.sh review s --head 212b32e1c96c5c0d242ff53c6a6a40e255c94882 https://github.com/o/r/pull/7] gh pr view 7 --repo o/r --json baseRefName\,changedFiles

```diff
-gh pr view 7 --repo o/r --json baseRefName\,changedFiles
```

## dropped_review_head_space_own calls:[bash <tree>/bin/swarm.sh review s --head 212b32e1c96c5c0d242ff53c6a6a40e255c94882 https://github.com/o/r/pull/7] gh pr view 7 --repo o/r --json headRefOid

```diff
-gh pr view 7 --repo o/r --json headRefOid
```

## dropped_review_head_space_own calls:fg

```diff
^
+gh pr list --repo o/r --head story/s --state open --json url
+gh pr view 7 --repo o/r --json headRefOid
+gh pr view 7 --repo o/r --json baseRefName\,changedFiles
```

