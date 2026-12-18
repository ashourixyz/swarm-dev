---
story: pr-url-renamed-repo
kind: fix
pr: 2186
---

# dropped-lines asks GitHub whether a repo that is not origin's is its moved name

When the clone's origin is not the PR URL's owner/repo, pr_fetch asks GitHub once (`gh api repos/<owner/repo> --jq .full_name`) whether that repo is origin's under a former name, before it stops.
The stop is as before: the fixture's gh stub answers no such read, so it fails and the stop names origin.

## dropped_lines_other_origin file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh dropped-lines	api repos/o/r/pulls/:id/commits	rest	paginate	0
+<time>	-	swarm.sh dropped-lines	api repos/o/r	rest	-	1
```

## dropped_lines_other_origin calls:fg

```diff
 gh api --paginate repos/o/r/pulls/7/commits\?per_page=100 --jq .\[\].sha
+gh api repos/o/r --jq .full_name
```
