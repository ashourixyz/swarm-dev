---
story: release-stage-switch
kind: stage
---

# The body fixture of the release forms makes the patch gate's gh calls only where the forms exist

The story moves release_due and release_stage to the binary's `_reader release-due` and `_reader release-stage` forms.
Its body fixture, fx_reader_stage_body, runs both forms on the tree's binary.
In a tree with no cmd/swarm/reader_stage.go it runs `true`, so that tree makes no gh call.
In a tree with the forms, release-stage reaches its patch branch and asks the patch gate.
The gate reads the origin's repo with `gh repo view`, then lists the merged PRs with `gh pr list`.
The fixture checks both forms' answers itself and drops their output, so only these two calls differ.

On the four next fixtures whose stage rule reaches the patch gate, the gate's `gh repo view` moves from a background step to the foreground.
The bash read the repo in `within ... gh repo view ... | json ...`, a pipeline whose gh call is a background step on Linux too.
The binary makes the same call, bounded by a context, on its own foreground path, so it now comes before the `gh pr list` of the merged PRs.
The calls and their order are otherwise the same.

## reader_stage_body calls:fg

```diff
^
+gh repo view <root>/origin.git --json nameWithOwner
+gh pr list --repo ashourixyz/swarm-dev --state merged --search merged:\>=2026-10-31 --json number\,headRefName\,mergeCommit\,author --limit 1000
```

## stage_next_patch calls:[bash <tree>/bin/swarm.sh next] gh repo view <root>/origin.git --json nameWithOwner

```diff
-gh repo view <root>/origin.git --json nameWithOwner
```

## stage_next_patch calls:fg

```diff
^
+gh repo view <root>/origin.git --json nameWithOwner
```

## stage_next_malformed calls:[bash <tree>/bin/swarm.sh next] gh repo view <root>/origin.git --json nameWithOwner

```diff
-gh repo view <root>/origin.git --json nameWithOwner
```

## stage_next_malformed calls:fg

```diff
^
+gh repo view <root>/origin.git --json nameWithOwner
```

## stage_next_deleted_malformed calls:[bash <tree>/bin/swarm.sh next] gh repo view <root>/origin.git --json nameWithOwner

```diff
-gh repo view <root>/origin.git --json nameWithOwner
```

## stage_next_deleted_malformed calls:fg

```diff
^
+gh repo view <root>/origin.git --json nameWithOwner
```

## stage_next_base_copy calls:[bash <tree>/bin/swarm.sh next] gh repo view <root>/origin.git --json nameWithOwner

```diff
-gh repo view <root>/origin.git --json nameWithOwner
```

## stage_next_base_copy calls:fg

```diff
^
+gh repo view <root>/origin.git --json nameWithOwner
```
