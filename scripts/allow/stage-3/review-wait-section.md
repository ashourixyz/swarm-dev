---
story: review-wait-section
kind: stage
---

# flow gains a review_wait section, and the commits cache keeps each commit's committer date

flow gains a `review_wait` section, which splits each PR's review wait into its causes, per epic and for all.
Every fixture that prints flow's sections shows it, and the two fixtures that run it alone get its rows, exit 0 and the one gh call for a PR it reads.
A tree from before the section has no such section, so those two fail there.
The commits cache (ghcache's Commits and gh_cache.py's commits) now keeps each commit's `committer.date`, which the section reads for merge-in times.
Every fixture that writes a commits cache file shows the new field, `null` where the stub gives no date.

## flow_ci_health file:<root>/proj/.swarm/gh-cache/o--r/commits/1-<time>.json

```diff
-[[{"sha": "c1a", "commit": {"message": null}}]]
\ No newline at end of file
+[[{"sha": "c1a", "commit": {"message": null, "committer": {"date": null}}}]]
\ No newline at end of file
```

## flow_ci_health file:<root>/proj/.swarm/gh-cache/o--r/commits/11-<time>.json

```diff
-[[{"sha": "c11a", "commit": {"message": null}}]]
\ No newline at end of file
+[[{"sha": "c11a", "commit": {"message": null, "committer": {"date": null}}}]]
\ No newline at end of file
```

## flow_ci_health file:<root>/proj/.swarm/gh-cache/o--r/commits/12-<time>.json

```diff
-[[{"sha": "c12a", "commit": {"message": null}}]]
\ No newline at end of file
+[[{"sha": "c12a", "commit": {"message": null, "committer": {"date": null}}}]]
\ No newline at end of file
```

## flow_ci_health file:<root>/proj/.swarm/gh-cache/o--r/commits/2-<time>.json

```diff
-[[{"sha": "c2a", "commit": {"message": null}}, {"sha": "c2b", "commit": {"message": null}}]]
\ No newline at end of file
+[[{"sha": "c2a", "commit": {"message": null, "committer": {"date": null}}}, {"sha": "c2b", "commit": {"message": null, "committer": {"date": null}}}]]
\ No newline at end of file
```

## flow_ci_health file:<root>/proj/.swarm/gh-cache/o--r/commits/3-<time>.json

```diff
-[[{"sha": "c3a", "commit": {"message": null}}]]
\ No newline at end of file
+[[{"sha": "c3a", "commit": {"message": null, "committer": {"date": null}}}]]
\ No newline at end of file
```

## flow_ci_health file:<root>/proj/.swarm/gh-cache/o--r/commits/4-<time>.json

```diff
-[[{"sha": "c4a", "commit": {"message": null}}]]
\ No newline at end of file
+[[{"sha": "c4a", "commit": {"message": null, "committer": {"date": null}}}]]
\ No newline at end of file
```

## flow_ci_health file:<root>/proj/.swarm/gh-cache/o--r/commits/5-<time>.json

```diff
-[[{"sha": "c5a", "commit": {"message": null}}]]
\ No newline at end of file
+[[{"sha": "c5a", "commit": {"message": null, "committer": {"date": null}}}]]
\ No newline at end of file
```

## flow_sections_body stdout

```diff
 1	2	2	0	0	-	-	-	-	0	-	-	0	0	-	0% (0 of 1)
 
+## review_wait
+epic	prs	review_wait_min	stacked	merges	stopped	rounds	quiet	not_logged	merge_ins_unread	other
+all	2	60	none logged	none logged	not measured	none logged	none	none	none	60/100%
+e1	2	1360	none logged	none logged	not measured	20/1%	none	none	40/3%	1300/96%
+e2	3	8930	none logged	none logged	not measured	none logged	none	none	none	8930/100%
+all	7	10350	none logged	none logged	not measured	20/<1%	none	none	40/<1%	10290/99%
+largest part: rounds, 20 of 10350 minutes of review wait (<1%)
+
```

## flow_sections_body file:<root>/proj/.swarm/gh-cache/o--r/commits/1-<time>.json

```diff
-[[{"sha": "c1a", "commit": {"message": null}}]]
\ No newline at end of file
+[[{"sha": "c1a", "commit": {"message": null, "committer": {"date": null}}}]]
\ No newline at end of file
```

## flow_sections_body file:<root>/proj/.swarm/gh-cache/o--r/commits/11-<time>.json

```diff
-[[{"sha": "c11a", "commit": {"message": null}}]]
\ No newline at end of file
+[[{"sha": "c11a", "commit": {"message": null, "committer": {"date": null}}}]]
\ No newline at end of file
```

## flow_sections_body file:<root>/proj/.swarm/gh-cache/o--r/commits/12-<time>.json

```diff
-[[{"sha": "c12a", "commit": {"message": null}}]]
\ No newline at end of file
+[[{"sha": "c12a", "commit": {"message": null, "committer": {"date": null}}}]]
\ No newline at end of file
```

## flow_sections_body file:<root>/proj/.swarm/gh-cache/o--r/commits/2-<time>.json

```diff
-[[{"sha": "c2a", "commit": {"message": null}}, {"sha": "c2b", "commit": {"message": null}}]]
\ No newline at end of file
+[[{"sha": "c2a", "commit": {"message": null, "committer": {"date": null}}}, {"sha": "c2b", "commit": {"message": null, "committer": {"date": null}}}]]
\ No newline at end of file
```

## flow_sections_body file:<root>/proj/.swarm/gh-cache/o--r/commits/3-<time>.json

```diff
-[[{"sha": "c3a", "commit": {"message": null}}]]
\ No newline at end of file
+[[{"sha": "c3a", "commit": {"message": null, "committer": {"date": null}}}]]
\ No newline at end of file
```

## flow_sections_body file:<root>/proj/.swarm/gh-cache/o--r/commits/4-<time>.json

```diff
-[[{"sha": "c4a", "commit": {"message": null}}]]
\ No newline at end of file
+[[{"sha": "c4a", "commit": {"message": null, "committer": {"date": null}}}]]
\ No newline at end of file
```

## flow_sections_body file:<root>/proj/.swarm/gh-cache/o--r/commits/5-<time>.json

```diff
-[[{"sha": "c5a", "commit": {"message": null}}]]
\ No newline at end of file
+[[{"sha": "c5a", "commit": {"message": null, "committer": {"date": null}}}]]
\ No newline at end of file
```

## flow_ci_health_body file:<root>/proj/.swarm/gh-cache/o--r/commits/1-<time>.json

```diff
-[[{"sha": "c1a", "commit": {"message": null}}]]
\ No newline at end of file
+[[{"sha": "c1a", "commit": {"message": null, "committer": {"date": null}}}]]
\ No newline at end of file
```

## flow_ci_health_body file:<root>/proj/.swarm/gh-cache/o--r/commits/11-<time>.json

```diff
-[[{"sha": "c11a", "commit": {"message": null}}]]
\ No newline at end of file
+[[{"sha": "c11a", "commit": {"message": null, "committer": {"date": null}}}]]
\ No newline at end of file
```

## flow_ci_health_body file:<root>/proj/.swarm/gh-cache/o--r/commits/12-<time>.json

```diff
-[[{"sha": "c12a", "commit": {"message": null}}]]
\ No newline at end of file
+[[{"sha": "c12a", "commit": {"message": null, "committer": {"date": null}}}]]
\ No newline at end of file
```

## flow_ci_health_body file:<root>/proj/.swarm/gh-cache/o--r/commits/2-<time>.json

```diff
-[[{"sha": "c2a", "commit": {"message": null}}, {"sha": "c2b", "commit": {"message": null}}]]
\ No newline at end of file
+[[{"sha": "c2a", "commit": {"message": null, "committer": {"date": null}}}, {"sha": "c2b", "commit": {"message": null, "committer": {"date": null}}}]]
\ No newline at end of file
```

## flow_ci_health_body file:<root>/proj/.swarm/gh-cache/o--r/commits/3-<time>.json

```diff
-[[{"sha": "c3a", "commit": {"message": null}}]]
\ No newline at end of file
+[[{"sha": "c3a", "commit": {"message": null, "committer": {"date": null}}}]]
\ No newline at end of file
```

## flow_ci_health_body file:<root>/proj/.swarm/gh-cache/o--r/commits/4-<time>.json

```diff
-[[{"sha": "c4a", "commit": {"message": null}}]]
\ No newline at end of file
+[[{"sha": "c4a", "commit": {"message": null, "committer": {"date": null}}}]]
\ No newline at end of file
```

## flow_ci_health_body file:<root>/proj/.swarm/gh-cache/o--r/commits/5-<time>.json

```diff
-[[{"sha": "c5a", "commit": {"message": null}}]]
\ No newline at end of file
+[[{"sha": "c5a", "commit": {"message": null, "committer": {"date": null}}}]]
\ No newline at end of file
```

## flow_merge_ins file:<root>/proj/.swarm/gh-cache/o--r/commits/1-<time>.json

```diff
-[[{"sha": "fb31f240a6baa90c2b1d2c35a8b6e754f872321e", "commit": {"message": "c"}}, {"sha": "a91fa33958f558dcb9f28755d28fa1efdf60f183", "commit": {"message": "Merge branch 'main' into story/alpha\n\nbody"}}]]
\ No newline at end of file
+[[{"sha": "fb31f240a6baa90c2b1d2c35a8b6e754f872321e", "commit": {"message": "c", "committer": {"date": null}}}, {"sha": "a91fa33958f558dcb9f28755d28fa1efdf60f183", "commit": {"message": "Merge branch 'main' into story/alpha\n\nbody", "committer": {"date": null}}}]]
\ No newline at end of file
```

## flow_merge_ins file:<root>/proj/.swarm/gh-cache/o--r/commits/11-<time>.json

```diff
-[[{"sha": "fb31f240a6baa90c2b1d2c35a8b6e754f872321e", "commit": {"message": "c"}}, {"sha": "a91fa33958f558dcb9f28755d28fa1efdf60f183", "commit": {"message": "Merge branch 'main' into story/alpha\n\nbody"}}, {"sha": "--output=x", "commit": {"message": "Merge origin/main into story/omega"}}]]
\ No newline at end of file
+[[{"sha": "fb31f240a6baa90c2b1d2c35a8b6e754f872321e", "commit": {"message": "c", "committer": {"date": null}}}, {"sha": "a91fa33958f558dcb9f28755d28fa1efdf60f183", "commit": {"message": "Merge branch 'main' into story/alpha\n\nbody", "committer": {"date": null}}}, {"sha": "--output=x", "commit": {"message": "Merge origin/main into story/omega", "committer": {"date": null}}}]]
\ No newline at end of file
```

## flow_merge_ins file:<root>/proj/.swarm/gh-cache/o--r/commits/12-<time>.json

```diff
-[[{"sha": "8bc74752bec391091e65a5ffb47dfc2f162e280d", "commit": {"message": "c"}}, {"sha": "17a13710a954cbcc0a0305bc424fd488c84f598d", "commit": {"message": "Merge branch 'main' into story/psi\n\nbody"}}]]
\ No newline at end of file
+[[{"sha": "8bc74752bec391091e65a5ffb47dfc2f162e280d", "commit": {"message": "c", "committer": {"date": null}}}, {"sha": "17a13710a954cbcc0a0305bc424fd488c84f598d", "commit": {"message": "Merge branch 'main' into story/psi\n\nbody", "committer": {"date": null}}}]]
\ No newline at end of file
```

## flow_merge_ins file:<root>/proj/.swarm/gh-cache/o--r/commits/2-<time>.json

```diff
-[[{"sha": "8384a0a11206fb4542a6495b61e4ce1915b77428", "commit": {"message": "c"}}, {"sha": "a4f3336c70a8007464a0275602f916b1e1cd0aee", "commit": {"message": "Merge remote-tracking branch 'origin/main' into story/beta\n\nbody"}}]]
\ No newline at end of file
+[[{"sha": "8384a0a11206fb4542a6495b61e4ce1915b77428", "commit": {"message": "c", "committer": {"date": null}}}, {"sha": "a4f3336c70a8007464a0275602f916b1e1cd0aee", "commit": {"message": "Merge remote-tracking branch 'origin/main' into story/beta\n\nbody", "committer": {"date": null}}}]]
\ No newline at end of file
```

## flow_merge_ins file:<root>/proj/.swarm/gh-cache/o--r/commits/3-<time>.json

```diff
-[[{"sha": "0fc389376327e8e2d7b88ce7608fb6ce9c2049e3", "commit": {"message": "c"}}, {"sha": "a810d58566bac171e3cd184b65c6c5a5a91af205", "commit": {"message": "Merge origin/main into story/gamma\n\nbody"}}]]
\ No newline at end of file
+[[{"sha": "0fc389376327e8e2d7b88ce7608fb6ce9c2049e3", "commit": {"message": "c", "committer": {"date": null}}}, {"sha": "a810d58566bac171e3cd184b65c6c5a5a91af205", "commit": {"message": "Merge origin/main into story/gamma\n\nbody", "committer": {"date": null}}}]]
\ No newline at end of file
```

## flow_merge_ins file:<root>/proj/.swarm/gh-cache/o--r/commits/5-<time>.json

```diff
-[[{"sha": "1fdb59a4e0658c44a86b052f734e67c070009188", "commit": {"message": "c"}}, {"sha": "2f8f069d537a01912a801f61a9ff94b5e34d882b", "commit": {"message": "Merge branch 'main' into story/outcomes-story-with-a-name-past-thirty-two\n\nbody"}}]]
\ No newline at end of file
+[[{"sha": "1fdb59a4e0658c44a86b052f734e67c070009188", "commit": {"message": "c", "committer": {"date": null}}}, {"sha": "2f8f069d537a01912a801f61a9ff94b5e34d882b", "commit": {"message": "Merge branch 'main' into story/outcomes-story-with-a-name-past-thirty-two\n\nbody", "committer": {"date": null}}}]]
\ No newline at end of file
```

## flow_review_wait stdout

```diff
-error: review_wait: no flow section review_wait
+epic	prs	review_wait_min	stacked	merges	stopped	rounds	quiet	not_logged	merge_ins_unread	other
+all	2	60	none logged	none logged	not measured	none logged	none	none	none	60/100%
+e1	2	1360	none logged	none logged	not measured	20/1%	none	none	40/3%	1300/96%
+e2	3	8930	none logged	none logged	not measured	none logged	none	none	none	8930/100%
+all	7	10350	none logged	none logged	not measured	20/<1%	none	none	40/<1%	10290/99%
+largest part: rounds, 20 of 10350 minutes of review wait (<1%)
```

## flow_review_wait exit

```diff
-1
+0
```

## flow_review_wait file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh flow	pr list	graphql	-	0
 <time>	-	swarm.sh flow	pr list	graphql	-	0
 <time>	-	swarm.sh flow	pr list	graphql	-	0
 <time>	-	swarm.sh flow	pr list	graphql	-	0
 <time>	-	swarm.sh flow	pr list	graphql	-	0
 <time>	-	swarm.sh flow	pr list	graphql	-	0
 <time>	-	swarm.sh flow	pr list	graphql	-	0
 <time>	-	swarm.sh flow	pr list	graphql	-	0
 <time>	-	swarm.sh flow	pr list	graphql	-	0
+<time>	-	swarm.sh flow	api repos/o/r/pulls/:id	rest	-	1
```

## flow_review_wait calls:fg

```diff
 gh pr list -R o/r --state merged --limit 1000 --json url\,mergedAt\,title\,body\,files --search merged:2026-11-02..2026-11-25
+gh api repos/o/r/pulls/1
```

## flow_merge_ins_body file:<root>/proj/.swarm/gh-cache/o--r/commits/1-<time>.json

```diff
-[[{"sha": "fb31f240a6baa90c2b1d2c35a8b6e754f872321e", "commit": {"message": "c"}}, {"sha": "a91fa33958f558dcb9f28755d28fa1efdf60f183", "commit": {"message": "Merge branch 'main' into story/alpha\n\nbody"}}]]
\ No newline at end of file
+[[{"sha": "fb31f240a6baa90c2b1d2c35a8b6e754f872321e", "commit": {"message": "c", "committer": {"date": null}}}, {"sha": "a91fa33958f558dcb9f28755d28fa1efdf60f183", "commit": {"message": "Merge branch 'main' into story/alpha\n\nbody", "committer": {"date": null}}}]]
\ No newline at end of file
```

## flow_merge_ins_body file:<root>/proj/.swarm/gh-cache/o--r/commits/11-<time>.json

```diff
-[[{"sha": "fb31f240a6baa90c2b1d2c35a8b6e754f872321e", "commit": {"message": "c"}}, {"sha": "a91fa33958f558dcb9f28755d28fa1efdf60f183", "commit": {"message": "Merge branch 'main' into story/alpha\n\nbody"}}, {"sha": "--output=x", "commit": {"message": "Merge origin/main into story/omega"}}]]
\ No newline at end of file
+[[{"sha": "fb31f240a6baa90c2b1d2c35a8b6e754f872321e", "commit": {"message": "c", "committer": {"date": null}}}, {"sha": "a91fa33958f558dcb9f28755d28fa1efdf60f183", "commit": {"message": "Merge branch 'main' into story/alpha\n\nbody", "committer": {"date": null}}}, {"sha": "--output=x", "commit": {"message": "Merge origin/main into story/omega", "committer": {"date": null}}}]]
\ No newline at end of file
```

## flow_merge_ins_body file:<root>/proj/.swarm/gh-cache/o--r/commits/12-<time>.json

```diff
-[[{"sha": "8bc74752bec391091e65a5ffb47dfc2f162e280d", "commit": {"message": "c"}}, {"sha": "17a13710a954cbcc0a0305bc424fd488c84f598d", "commit": {"message": "Merge branch 'main' into story/psi\n\nbody"}}]]
\ No newline at end of file
+[[{"sha": "8bc74752bec391091e65a5ffb47dfc2f162e280d", "commit": {"message": "c", "committer": {"date": null}}}, {"sha": "17a13710a954cbcc0a0305bc424fd488c84f598d", "commit": {"message": "Merge branch 'main' into story/psi\n\nbody", "committer": {"date": null}}}]]
\ No newline at end of file
```

## flow_merge_ins_body file:<root>/proj/.swarm/gh-cache/o--r/commits/2-<time>.json

```diff
-[[{"sha": "8384a0a11206fb4542a6495b61e4ce1915b77428", "commit": {"message": "c"}}, {"sha": "a4f3336c70a8007464a0275602f916b1e1cd0aee", "commit": {"message": "Merge remote-tracking branch 'origin/main' into story/beta\n\nbody"}}]]
\ No newline at end of file
+[[{"sha": "8384a0a11206fb4542a6495b61e4ce1915b77428", "commit": {"message": "c", "committer": {"date": null}}}, {"sha": "a4f3336c70a8007464a0275602f916b1e1cd0aee", "commit": {"message": "Merge remote-tracking branch 'origin/main' into story/beta\n\nbody", "committer": {"date": null}}}]]
\ No newline at end of file
```

## flow_merge_ins_body file:<root>/proj/.swarm/gh-cache/o--r/commits/3-<time>.json

```diff
-[[{"sha": "0fc389376327e8e2d7b88ce7608fb6ce9c2049e3", "commit": {"message": "c"}}, {"sha": "a810d58566bac171e3cd184b65c6c5a5a91af205", "commit": {"message": "Merge origin/main into story/gamma\n\nbody"}}]]
\ No newline at end of file
+[[{"sha": "0fc389376327e8e2d7b88ce7608fb6ce9c2049e3", "commit": {"message": "c", "committer": {"date": null}}}, {"sha": "a810d58566bac171e3cd184b65c6c5a5a91af205", "commit": {"message": "Merge origin/main into story/gamma\n\nbody", "committer": {"date": null}}}]]
\ No newline at end of file
```

## flow_merge_ins_body file:<root>/proj/.swarm/gh-cache/o--r/commits/5-<time>.json

```diff
-[[{"sha": "1fdb59a4e0658c44a86b052f734e67c070009188", "commit": {"message": "c"}}, {"sha": "2f8f069d537a01912a801f61a9ff94b5e34d882b", "commit": {"message": "Merge branch 'main' into story/outcomes-story-with-a-name-past-thirty-two\n\nbody"}}]]
\ No newline at end of file
+[[{"sha": "1fdb59a4e0658c44a86b052f734e67c070009188", "commit": {"message": "c", "committer": {"date": null}}}, {"sha": "2f8f069d537a01912a801f61a9ff94b5e34d882b", "commit": {"message": "Merge branch 'main' into story/outcomes-story-with-a-name-past-thirty-two\n\nbody", "committer": {"date": null}}}]]
\ No newline at end of file
```

## flow_review_wait_body stdout

```diff
^
+epic	prs	review_wait_min	stacked	merges	stopped	rounds	quiet	not_logged	merge_ins_unread	other
+e1	2	100	30/30%	15/15%	10/10%	20/20%	5/5%	none	none	20/20%
+e2	1	30	none logged	none logged	none logged	none logged	none	none	30/100%	none
+all	3	130	30/23%	15/12%	10/8%	20/15%	5/4%	none	30/23%	20/15%
+largest part: stacked, 30 of 130 minutes of review wait (23%)
```

## flow_review_wait_body stderr

```diff
-swarm: _section: the runner 'flow' has no section 'review_wait'
```

## flow_review_wait_body exit

```diff
-2
+0
```

## flow_review_wait_body files

```diff
^
+written <root>/proj/.swarm/gh-calls.tsv
```

## flow_review_wait_body file:<root>/proj/.swarm/gh-calls.tsv

```diff
^
+<time>	-	swarm.sh flow	api repos/o/r/pulls/:id	rest	-	1
```

## flow_review_wait_body calls:fg

```diff
^
+gh api repos/o/r/pulls/3
```
