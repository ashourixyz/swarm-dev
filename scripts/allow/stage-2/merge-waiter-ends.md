---
story: merge-waiter-ends
pr: 1736
kind: fix
---

# merge looks at its PR once before it enqueues

Before it takes merge's lock on a base with a merge queue, swarm.sh merge reads the PR's state once (the binary's _merge-waiter check), so a PR that merged or closed is not enqueued and the queue's wait gets the time the whole wait has left.

## merge_queue file:<root>/gh.log

```diff
 api graphql -f o=o -f r=r -f b=main -f query=query($o: String!, $r: String!, $b: String!) { repository(owner: $o, name: $r) { mergeQueue(branch: $b) { id } } }
+pr view 7 --repo o/r --json state
```

## merge_queue file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh merge	api graphql	graphql	-	0
+<time>	-	swarm.sh merge	pr view	graphql	-	0
 <time>	-	swarm.sh merge	pr merge	graphql	-	0
```

## merge_queue calls:fg

```diff
 gh api graphql -f o=o -f r=r -f b=main -f query=query\(\$o:\ String\!\,\ \$r:\ String\!\,\ \$b:\ String\!\)\ \{\ repository\(owner:\ \$o\,\ name:\ \$r\)\ \{\ mergeQueue\(branch:\ \$b\)\ \{\ id\ \}\ \}\ \}
+gh pr view 7 --repo o/r --json state
```
