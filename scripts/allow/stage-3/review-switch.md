---
story: review-switch
kind: stage
---

# review runs in Go

swarm.sh review now runs in the binary (cmd/swarm/review.go), and mark_review's bash is gone.
Every review fixture prints, exits and writes what it did; only where its gh reads are placed differs.

- review, review_head and review_decline: bash's review_heads ran each `gh pr list` and `gh pr view` of review --head through within, whose perl forks gh into a process group of its own, and the run placed those reads in a background step.
  The binary's Heads runs them itself, in a process group of its own that its bound kills, so the same reads, in the same order, are on calls:fg now.
  The threads' graphql read and ci_gate's reads were the binary's on both trees, and stay where they were.
  review_body runs the binary's review alone on a tree with bin/ported/review, and mark_review on one without, and is the same on both.

## review calls:[background calls (FX_STEPS=one)] gh pr list --repo o/r --head story/hh --state open --json url

```diff
-gh pr list --repo o/r --head story/hh --state open --json url
-gh pr view 7 --repo o/r --json headRefOid
-gh pr list --repo o/r --head story/hh --state open --json url
-gh pr view 7 --repo o/r --json headRefOid
```

## review calls:fg

```diff
 herdr agent list
 herdr agent list
 herdr agent list
 herdr agent list
 herdr agent list
 herdr agent list
 herdr agent list
 herdr agent list
+gh pr list --repo o/r --head story/hh --state open --json url
+gh pr view 7 --repo o/r --json headRefOid
```

```diff
 gh pr view 7 --repo o/r --json headRefOid
 gh api graphql --hostname github.com -f query=query\(\$owner:\ String\!\,\ \$name:\ String\!\,\ \$number:\ Int\!\,\ \$after:\ String\)\ \{\ repository\(owner:\ \$owner\,\ name:\ \$name\)\ \{\ pullRequest\(number:\ \$number\)\ \{\ headRefOid\ reviewThreads\(first:\ 100\,\ after:\ \$after\)\ \{\ pageInfo\ \{\ hasNextPage\ endCursor\ \}\ nodes\ \{\ id\ isResolved\ path\ line\ originalLine\ comments\(first:\ 1\)\ \{\ nodes\ \{\ body\ author\ \{\ __typename\ login\ \}\ \}\ \}\ \}\ \}\ \}\ \}\ \} -f owner=o -f name=r -F number=7
+gh pr list --repo o/r --head story/hh --state open --json url
+gh pr view 7 --repo o/r --json headRefOid
```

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

