---
story: merge-methods-read-retry
pr: 1950
kind: fix
---

# merge reads the repo's merge methods in the binary

merge_pr's read of the repo's merge methods moves from a bash pipeline (gh repo view piped into json) to the binary's `_ci-gate methods`, which tries the read again on a network failure.
The call is the same, word for word, but the binary runs it in the foreground step, so it leaves the pipeline's background step and joins calls:fg after the read before it.

## dropped_merge_own_story calls:[bash <tree>/bin/gh-shim/gh repo view o/r --json squashMergeAllowed,mergeCommitAllowed,rebaseMergeAllowed] gh repo view o/r --json squashMergeAllowed\,mergeCommitAllowed\,rebaseMergeAllowed

```diff
-gh repo view o/r --json squashMergeAllowed\,mergeCommitAllowed\,rebaseMergeAllowed
```

## dropped_merge_own_story calls:fg

```diff
 gh repo view <root>/origin.git --json nameWithOwner
+gh repo view o/r --json squashMergeAllowed\,mergeCommitAllowed\,rebaseMergeAllowed
```

## merge_board calls:[bash <tree>/bin/gh-shim/gh repo view o/r --json squashMergeAllowed,mergeCommitAllowed,rebaseMergeAllowed] gh repo view o/r --json squashMergeAllowed\,mergeCommitAllowed\,rebaseMergeAllowed

```diff
-gh repo view o/r --json squashMergeAllowed\,mergeCommitAllowed\,rebaseMergeAllowed
```

## merge_board calls:fg

```diff
 gh pr diff 7 --repo o/r --color never
+gh repo view o/r --json squashMergeAllowed\,mergeCommitAllowed\,rebaseMergeAllowed
```

## merge_direct calls:[bash <tree>/bin/gh-shim/gh repo view o/r --json squashMergeAllowed,mergeCommitAllowed,rebaseMergeAllowed] gh repo view o/r --json squashMergeAllowed\,mergeCommitAllowed\,rebaseMergeAllowed

```diff
-gh repo view o/r --json squashMergeAllowed\,mergeCommitAllowed\,rebaseMergeAllowed
```

## merge_direct calls:fg

```diff
 gh api --paginate --jq .\[\]\ \|\ \"\\\(.sha\)\ \\\(.parents\ \|\ length\)\" repos/o/r/pulls/7/commits\?per_page=100
+gh repo view o/r --json squashMergeAllowed\,mergeCommitAllowed\,rebaseMergeAllowed
```

## merge_elsewhere calls:[bash <tree>/bin/gh-shim/gh repo view o/r --json squashMergeAllowed,mergeCommitAllowed,rebaseMergeAllowed] gh repo view o/r --json squashMergeAllowed\,mergeCommitAllowed\,rebaseMergeAllowed

```diff
-gh repo view o/r --json squashMergeAllowed\,mergeCommitAllowed\,rebaseMergeAllowed
```

## merge_elsewhere calls:fg

```diff
 gh api --paginate --jq .\[\]\ \|\ \"\\\(.sha\)\ \\\(.parents\ \|\ length\)\" repos/o/r/pulls/7/commits\?per_page=100
+gh repo view o/r --json squashMergeAllowed\,mergeCommitAllowed\,rebaseMergeAllowed
```

## merge_queue calls:[bash <tree>/bin/gh-shim/gh repo view o/r --json squashMergeAllowed,mergeCommitAllowed,rebaseMergeAllowed] gh repo view o/r --json squashMergeAllowed\,mergeCommitAllowed\,rebaseMergeAllowed

```diff
-gh repo view o/r --json squashMergeAllowed\,mergeCommitAllowed\,rebaseMergeAllowed
```

## merge_queue calls:fg

```diff
 gh api --paginate --jq .\[\]\ \|\ \"\\\(.sha\)\ \\\(.parents\ \|\ length\)\" repos/o/r/pulls/7/commits\?per_page=100
+gh repo view o/r --json squashMergeAllowed\,mergeCommitAllowed\,rebaseMergeAllowed
```

## merge_readers_code calls:[bash <tree>/bin/gh-shim/gh repo view ashourixyz/swarm-dev --json squashMergeAllowed,mergeCommitAllowed,rebaseMergeAllowed] gh repo view ashourixyz/swarm-dev --json squashMergeAllowed\,mergeCommitAllowed\,rebaseMergeAllowed

```diff
-gh repo view ashourixyz/swarm-dev --json squashMergeAllowed\,mergeCommitAllowed\,rebaseMergeAllowed
```

## merge_readers_code calls:fg

```diff
 gh api --paginate --jq .\[\]\ \|\ \"\\\(.sha\)\ \\\(.parents\ \|\ length\)\" repos/ashourixyz/swarm-dev/pulls/7/commits\?per_page=100
+gh repo view ashourixyz/swarm-dev --json squashMergeAllowed\,mergeCommitAllowed\,rebaseMergeAllowed
```

## merge_readers_unprotected calls:[bash <tree>/bin/gh-shim/gh repo view o/r --json squashMergeAllowed,mergeCommitAllowed,rebaseMergeAllowed] gh repo view o/r --json squashMergeAllowed\,mergeCommitAllowed\,rebaseMergeAllowed

```diff
-gh repo view o/r --json squashMergeAllowed\,mergeCommitAllowed\,rebaseMergeAllowed
```

## merge_readers_unprotected calls:fg

```diff
 gh api --paginate --jq .\[\]\ \|\ \"\\\(.sha\)\ \\\(.parents\ \|\ length\)\" repos/o/r/pulls/7/commits\?per_page=100
+gh repo view o/r --json squashMergeAllowed\,mergeCommitAllowed\,rebaseMergeAllowed
```

## merge_red_main calls:[bash <tree>/bin/gh-shim/gh repo view o/r --json squashMergeAllowed,mergeCommitAllowed,rebaseMergeAllowed] gh repo view o/r --json squashMergeAllowed\,mergeCommitAllowed\,rebaseMergeAllowed

```diff
-gh repo view o/r --json squashMergeAllowed\,mergeCommitAllowed\,rebaseMergeAllowed
```

## merge_red_main calls:fg

```diff
 gh api --paginate --jq .\[\]\ \|\ \"\\\(.sha\)\ \\\(.parents\ \|\ length\)\" repos/o/r/pulls/7/commits\?per_page=100
+gh repo view o/r --json squashMergeAllowed\,mergeCommitAllowed\,rebaseMergeAllowed
```
