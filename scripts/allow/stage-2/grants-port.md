---
story: grants-port
kind: stage
---

# merge_grant's pinned grant read runs in Go

merge_grant now finds the HLD over a PR through the binary's `_reader pr-hld` (cmd/swarm/reader_prhld.go, internal/merge's PRHLD), where bash's pr_hld ran.
pr_hld read the board repo's name and the PR with `gh repo view ... | json ...` and `gh pr view ... | json ...`.
Each gh ran on the left of a pipe, which the run places as a background step of its own.
The Go makes the same two calls, with the same arguments and in the same order, in the foreground.
So both move from their own steps to calls:fg, after the PR's commits read.

macOS's bash 3.2 also printed `view: unbound variable` from pr_hld's EXIT trap on this fixture.
bash 5, which CI runs, prints no such line, so no stderr hunk is here.

## merge_readers_grant_moved calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo o/r --json headRefOid,changedFiles,baseRefName] gh pr view 7 --repo o/r --json headRefOid\,changedFiles\,baseRefName

```diff
-gh pr view 7 --repo o/r --json headRefOid\,changedFiles\,baseRefName
```

## merge_readers_grant_moved calls:[bash <tree>/bin/gh-shim/gh repo view <root>/origin.git --json nameWithOwner] gh repo view <root>/origin.git --json nameWithOwner

```diff
-gh repo view <root>/origin.git --json nameWithOwner
```

## merge_readers_grant_moved calls:fg

```diff
 gh api --paginate --jq .\[\]\ \|\ \"\\\(.sha\)\ \\\(.parents\ \|\ length\)\" repos/o/r/pulls/7/commits\?per_page=100
+gh repo view <root>/origin.git --json nameWithOwner
+gh pr view 7 --repo o/r --json headRefOid\,changedFiles\,baseRefName
```
