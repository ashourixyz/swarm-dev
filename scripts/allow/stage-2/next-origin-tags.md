---
story: next-origin-tags
kind: fix
---

# next reads the release and stage tags from origin

`next` and `_step` now read the `v<x.y.z>` tags with one `git ls-remote origin refs/tags/v*`, as `merge --release` reads them.
A tree that read this clone's local tags counted a tag that only this clone has.
So each fixture whose tag is only in this clone, or on another commit on origin, prints a different step here.

On next_origin_stage_local, only this clone has v1.2.0, so stage v1.3.0 does not open, and the gate names the staged drafts instead.
On next_origin_release_local, only this clone has v1.2.0, so no patch is due, and the patch gate makes none of its gh calls or its cache file.
On next_origin_moved, origin's v1.2.0 is one fix later than this clone's, so the patch counts one commit since it, not two.
Its patch gate then walks from origin's commit, so the gate's cache file is named for that commit.
On next_origin_unread, origin cannot be read, so neither step opens, and `next` names the read on a `release-held:` line.
On next_origin_kept, the answer is kept in `.swarm/origin-tags` for 300 seconds: a tag pushed or deleted on origin shows once the kept answer is old, and a read that failed is read again on the next run.
The file holds origin's URL, origin/main's commit and each tag.

## next_origin_stage_local stdout

```diff
 == _step
-stage v1.3.0
-origin/main has a tag at or above v1.2.0, so stage v1.3.0 opens: set a b active (board PR under the epics grant)
+gate
+only you can move the board now:
+  staged epic: a, stage v1.3.0, after v1.2.0
+  staged epic: b, stage v1.3.0, after v1.2.0
```

```diff
-stage v1.3.0
-origin/main has a tag at or above v1.2.0, so stage v1.3.0 opens: set a b active (board PR under the epics grant)
+gate
+only you can move the board now:
+  staged epic: a, stage v1.3.0, after v1.2.0
+  staged epic: b, stage v1.3.0, after v1.2.0
```

## next_origin_release_local stdout

```diff
 == _step
-release
-origin/main has 1 commit(s) since v1.2.0 that change files outside the board, and every one is a fix: cut v1.2.1, a patch
+done
+nothing is open; start the next epic with /epic <title>
```

```diff
-release
-origin/main has 1 commit(s) since v1.2.0 that change files outside the board, and every one is a fix: cut v1.2.1, a patch
+done
+nothing is open; start the next epic with /epic <title>
```

## next_origin_release_local files

```diff
-written <root>/gh-cache/o--r/non-fix/rule3-docs%2F-a373073ae8b12bcd5f39628db4d3fb084fbe792e-eb2d3b98615c563eeb12b2483555d05c2e200413.json
```

## next_origin_release_local calls:fg

```diff
-gh repo view <root>/origin.git --json nameWithOwner
-gh pr list --repo o/r --state merged --search merged:\>=2026-10-31 --json number\,headRefName\,mergeCommit\,author --limit 1000
-gh repo view <root>/origin.git --json nameWithOwner
```

## next_origin_moved stdout

```diff
 == _step
 release
-origin/main has 2 commit(s) since v1.2.0 that change files outside the board, and every one is a fix: cut v1.2.1, a patch
+origin/main has 1 commit(s) since v1.2.0 that change files outside the board, and every one is a fix: cut v1.2.1, a patch
```

```diff
-origin/main has 2 commit(s) since v1.2.0 that change files outside the board, and every one is a fix: cut v1.2.1, a patch
+origin/main has 1 commit(s) since v1.2.0 that change files outside the board, and every one is a fix: cut v1.2.1, a patch
```

## next_origin_moved files

```diff
-written <root>/gh-cache/o--r/non-fix/rule3-docs%2F-a373073ae8b12bcd5f39628db4d3fb084fbe792e-88ad74cc9da754e53140fa2f254ab7f1d82b2324.json
+written <root>/gh-cache/o--r/non-fix/rule3-docs%2F-eb2d3b98615c563eeb12b2483555d05c2e200413-88ad74cc9da754e53140fa2f254ab7f1d82b2324.json
```

## next_origin_moved file:<root>/gh-cache/o--r/non-fix/rule3-docs%2F-eb2d3b98615c563eeb12b2483555d05c2e200413-88ad74cc9da754e53140fa2f254ab7f1d82b2324.json

```diff
^
+""
\ No newline at end of file
```

## next_origin_unread stdout

```diff
 == _step
-stage v1.3.0
-origin/main has a tag at or above v1.2.0, so stage v1.3.0 opens: set a b active (board PR under the epics grant)
+gate
+only you can move the board now:
+  staged epic: a, stage v1.3.0, after v1.2.0
+  staged epic: b, stage v1.3.0, after v1.2.0
```

```diff
-stage v1.3.0
-origin/main has a tag at or above v1.2.0, so stage v1.3.0 opens: set a b active (board PR under the epics grant)
+gate
+only you can move the board now:
+  staged epic: a, stage v1.3.0, after v1.2.0
+  staged epic: b, stage v1.3.0, after v1.2.0
+release-held: origin's tags could not be read, so next names no release or stage from them: git ls-remote origin refs/tags/v* exited 128
```

## next_origin_kept stdout

```diff
 == origin has no tag
-stage v1.3.0
-origin/main has a tag at or above v1.2.0, so stage v1.3.0 opens: set a b active (board PR under the epics grant)
+gate
+only you can move the board now:
+  staged epic: a, stage v1.3.0, after v1.2.0
+  staged epic: b, stage v1.3.0, after v1.2.0
```

```diff
 == v1.2.0 pushed, the kept answer fresh
-stage v1.3.0
-origin/main has a tag at or above v1.2.0, so stage v1.3.0 opens: set a b active (board PR under the epics grant)
+gate
+only you can move the board now:
+  staged epic: a, stage v1.3.0, after v1.2.0
+  staged epic: b, stage v1.3.0, after v1.2.0
```

```diff
 origin/main has a tag at or above v1.2.0, so stage v1.3.0 opens: set a b active (board PR under the epics grant)
 unlisted: not checked: open PRs of yours that no story or epic lists (gh pr list failed, exit 1)
 exit 0
 == the kept answer old
-stage v1.3.0
-origin/main has a tag at or above v1.2.0, so stage v1.3.0 opens: set a b active (board PR under the epics grant)
+gate
+only you can move the board now:
+  staged epic: a, stage v1.3.0, after v1.2.0
+  staged epic: b, stage v1.3.0, after v1.2.0
```

```diff
 == origin cannot be read
-stage v1.3.0
-origin/main has a tag at or above v1.2.0, so stage v1.3.0 opens: set a b active (board PR under the epics grant)
+gate
+only you can move the board now:
+  staged epic: a, stage v1.3.0, after v1.2.0
+  staged epic: b, stage v1.3.0, after v1.2.0
+release-held: origin's tags could not be read, so next names no release or stage from them: git ls-remote origin refs/tags/v* exited 128
```

## next_origin_kept files

```diff
 written <root>/proj/.swarm/gh-calls.tsv
+written <root>/proj/.swarm/origin-tags
```

## next_origin_kept file:<root>/proj/.swarm/origin-tags

```diff
^
+<root>/origin.git
+665e31a508be92f633b57623d327e5e14e96df60
+665e31a508be92f633b57623d327e5e14e96df60 refs/tags/v1.2.0
```
