---
story: grants-held-lines
kind: stage
---

# grants prints held: <why> in place of none for a PR under no HLD

`swarm.sh grants <PR URL>` prints Find's reason as its one line, `held: <why>`, wherever it printed a bare `none` for a PR.
The usage line says so.
A story, epic or HLD name still prints `none`, and a PR under an HLD prints what it did.

## usage stdout

```diff
-#   swarm.sh grants <story | epic | hld | PR URL>          the agreed HLD over it (a story's epic:, then parent: up to an epic with hld:; a PR's stories, or a board PR's touched epics and stories, all under one HLD) and its grants, one per line, or none
+#   swarm.sh grants <story | epic | hld | PR URL>          the agreed HLD over it (a story's epic:, then parent: up to an epic with hld:; a PR's stories, or a board PR's touched epics and stories, all under one HLD) and its grants, one per line, or none; a PR under none prints held: <why>
```

## go_paths_grants stdout

```diff
-none
+held: the PR changes internal/merge/x.go, which only the user merges
```

## grants_claude stdout

```diff
-none
+held: the PR changes .claude/settings.json, which only the user merges
```

## grants_github stdout

```diff
-none
+held: the PR changes .github/workflows/ci.yml, which only the user merges
```

## grants_hooks stdout

```diff
-none
+held: the PR changes hooks/x.sh, which only the user merges
```

## grants_makefile stdout

```diff
-none
+held: the PR changes Makefile, which only the user merges
```

## grants_gnumakefile stdout

```diff
-none
+held: the PR changes GNUmakefile, which only the user merges
```

## grants_makefile_lower stdout

```diff
-none
+held: the PR changes makefile, which only the user merges
```

## grants_guard stdout

```diff
-none
+held: the PR changes internal/guard/x.go, which only the user merges
```

## grants_merge stdout

```diff
-none
+held: the PR changes internal/merge/x.go, which only the user merges
```

## grants_release stdout

```diff
-none
+held: the PR changes internal/release/x.go, which only the user merges
```

## grants_agentenv stdout

```diff
-none
+held: the PR changes internal/agentenv/x.go, which only the user merges
```

## grants_layers stdout

```diff
-none
+held: the PR changes internal/layers/x.go, which only the user merges
```

## grants_plugin stdout

```diff
-none
+held: the PR changes .claude-plugin/marketplace.json, which only the user merges
```

## grants_foreign_github stdout

```diff
-none
+held: the PR changes .github/workflows/ci.yml, which only the user merges
```

## grants_norepo_own_dir stdout

```diff
-none
+held: the PR changes internal/merge/x.go, which only the user merges (plugin_repo could not answer whether o/r is this plugin's own repo, so its own paths are held in every repo)
```

## grants_plan_active_epic stdout

```diff
-none
+held: epic docs/epics/p-one.md is not a draft at the PR's head, and docs/hld/plan.md does not grant epics
```

## grants_plan_text stdout

```diff
-none
+held: the PR changes docs/hld/plan.md above its last ## Epics
```

## grants_plan_two_planned stdout

```diff
-none
+held: docs/hld/plan.md at the PR's head has not exactly one planned: YYYY-MM-DD line
```

## grants_plan_deletes_epic stdout

```diff
-none
+held: the PR changes docs/hld/plan.md, and is not a board PR that only plans one agreed HLD into epics
```

## grants_hld_no_plan stdout

```diff
-none
+held: the PR changes docs/hld/a.md, and is not a board PR that only plans one agreed HLD into epics
```

## grants_unlisted stdout

```diff
-none
+held: no story's prs: lists the PR, and it changes bin/x.sh, which is no story or epic file
```

## grants_other_repo stdout

```diff
-none
+held: no story's prs: lists the PR, and it is in x/y, not in the board's repo o/r
```

