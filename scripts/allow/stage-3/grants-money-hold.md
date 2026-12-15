---
story: grants-money-hold
kind: stage
---

# grants holds a money PR by merge's two money holds

`swarm.sh grants <PR URL>` holds a PR under an HLD as `swarm.sh merge` holds it for money.
A PR whose story costs money prints `held: <slug> costs money` alone.
A PR no story lists reads its diff with `gh pr diff`, and one that changes a `costs:` line prints `held: <url> changes a costs: line in <path>` alone.
So each board PR under an HLD makes that one new call, the plan PRs included, and prints what it did.

## grants_money stdout

```diff
-<root>/proj/docs/hld/a.md
-merge
+held: s costs money
```

## grants_costs_line stdout

```diff
-<root>/proj/docs/hld/a.md
-merge
+held: https://github.com/o/r/pull/9 changes a costs: line in docs/stories/s.md
```

## grants_costs_line calls:fg

```diff
 gh api -H Accept:\ application/vnd.github.raw repos/o/r/contents/docs/stories/s.md\?ref=1111111111111111111111111111111111111111
+gh pr diff 9 --repo o/r --color never
```

## grants_plan calls:fg

```diff
 gh api -H Accept:\ application/vnd.github.raw repos/o/r/contents/docs/hld/plan.md\?ref=1111111111111111111111111111111111111111
+gh pr diff 8 --repo o/r --color never
```

## grants_plan_epics_grant calls:fg

```diff
 gh api -H Accept:\ application/vnd.github.raw repos/o/r/contents/docs/hld/plan.md\?ref=1111111111111111111111111111111111111111
+gh pr diff 8 --repo o/r --color never
```
