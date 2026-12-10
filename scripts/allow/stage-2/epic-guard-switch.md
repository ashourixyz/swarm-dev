---
story: epic-guard-switch
kind: stage
---

# The epic guard's ticket and stage checks move to the binary

bash's epic_unticketed, stage_gate and draft_lead_why run the binary's _reader forms, and merge's epic guard reads the PR through the Go merge reader in place of merge_read.
The guard makes the same gh calls, in the same order, and lists the PR's files once a merge, as merge_files did.

The base tree listed the files inside merge_files' pipeline (`merge_files | json ...`), which the run places in a background step labelled by merge's argv.
The binary makes the same one call itself, right after the base read of the epic, so it is on calls:fg.

## epic_guard_merge_stage calls:[bash <tree>/bin/swarm.sh merge --board https://github.com/o/r/pull/7] gh api --paginate --slurp repos/o/r/pulls/7/files\?per_page=100

```diff
-gh api --paginate --slurp repos/o/r/pulls/7/files\?per_page=100
```

## epic_guard_merge_stage calls:fg

```diff
 gh api repos/o/r/contents/.github/workflows\?ref=1111111111111111111111111111111111111111
 gh api -H Accept:\ application/vnd.github.raw repos/o/r/contents/docs/epics/e1.md\?ref=1111111111111111111111111111111111111111
 gh api -H Accept:\ application/vnd.github.raw repos/o/r/contents/docs/epics/e1.md\?ref=main
+gh api --paginate --slurp repos/o/r/pulls/7/files\?per_page=100
```
