---
story: flow-stale-count
kind: stage
---

# flow's reviewers table counts stale findings beside fixed and declined

The per reviewer and kind table of `swarm.sh flow`'s `reviewers` section gains a `stale` column between `declined` and `decline_rate`.
It counts the findings logged with `swarm.sh log-finding --stale`.
No fixture has such a row, so each line below gains a 0 and no other cell changes.

The story named `stage-4/`, on the plan that stage 3 would exit first.
The HLD's 2026-12-26 note dropped that wait, and `scripts/stage-from.txt` still says stage 3, whose exit run reads only `stage-1/` to `stage-3/`.
So the entry is here, as `log-finding-stale`'s is.

## flow_reviewers stdout

```diff
-reviewer	kind	raised	fixed	declined	decline_rate	rework	deferred
-code-review	all	4	1	3	75%	1	1
-code-review	missing-case	2	1	1	50%	1	0
-code-review	nit	1	0	1	100%	1	0
-code-review	test-gap	1	0	1	100%	1	1
-codex	all	4	2	2	50%	0	1
-codex	nit	1	0	1	100%	0	0
-codex	test-gap	1	0	1	100%	0	1
-codex	all	1	1	0	0%	0	0
-codex	missing-case	1	1	0	0%	0	0
-fallback	all	1	0	1	100%	0	0
-fallback	nit	1	0	1	100%	0	0
-lead	all	1	0	1	100%	0	0
-lead	regression	1	0	1	100%	0	0
-skeptic	all	1	1	0	0%	1	0
-skeptic	regression	1	1	0	0%	1	0
-split-critic	all	5	3	2	40%	0	0
-split-critic	split	5	3	2	40%	0	0
-unknown	all	1	0	1	100%	0	0
-unknown	style	1	0	1	100%	0	0
-all	nit	3	0	3	100%	1	0
-all	split	5	3	2	40%	0	0
-all	test-gap	2	0	2	100%	1	2
-all	missing-case	3	2	1	33%	1	0
-all	regression	2	1	1	50%	1	0
-all	style	1	0	1	100%	0	0
-all	all	1	1	0	0%	0	0
-all	all	17	7	10	59%	2	2
+reviewer	kind	raised	fixed	declined	stale	decline_rate	rework	deferred
+code-review	all	4	1	3	0	75%	1	1
+code-review	missing-case	2	1	1	0	50%	1	0
+code-review	nit	1	0	1	0	100%	1	0
+code-review	test-gap	1	0	1	0	100%	1	1
+codex	all	4	2	2	0	50%	0	1
+codex	nit	1	0	1	0	100%	0	0
+codex	test-gap	1	0	1	0	100%	0	1
+codex	all	1	1	0	0	0%	0	0
+codex	missing-case	1	1	0	0	0%	0	0
+fallback	all	1	0	1	0	100%	0	0
+fallback	nit	1	0	1	0	100%	0	0
+lead	all	1	0	1	0	100%	0	0
+lead	regression	1	0	1	0	100%	0	0
+skeptic	all	1	1	0	0	0%	1	0
+skeptic	regression	1	1	0	0	0%	1	0
+split-critic	all	5	3	2	0	40%	0	0
+split-critic	split	5	3	2	0	40%	0	0
+unknown	all	1	0	1	0	100%	0	0
+unknown	style	1	0	1	0	100%	0	0
+all	nit	3	0	3	0	100%	1	0
+all	split	5	3	2	0	40%	0	0
+all	test-gap	2	0	2	0	100%	1	2
+all	missing-case	3	2	1	0	33%	1	0
+all	regression	2	1	1	0	50%	1	0
+all	style	1	0	1	0	100%	0	0
+all	all	1	1	0	0	0%	0	0
+all	all	17	7	10	0	59%	2	2
```

## flow_reviewers_body stdout

```diff
-reviewer	kind	raised	fixed	declined	decline_rate	rework	deferred
-code-review	all	4	1	3	75%	0	1
-code-review	missing-case	2	1	1	50%	0	0
-code-review	nit	1	0	1	100%	0	0
-code-review	test-gap	1	0	1	100%	0	1
-codex	all	2	1	1	50%	1	1
-codex	test-gap	1	0	1	100%	1	1
-codex	missing-case	1	1	0	0%	1	0
-fallback	all	1	0	1	100%	1	0
-fallback	nit	1	0	1	100%	1	0
-unknown	all	1	0	1	100%	1	0
-unknown	style	1	0	1	100%	1	0
-all	nit	2	0	2	100%	1	0
-all	test-gap	2	0	2	100%	1	2
-all	missing-case	3	2	1	33%	1	0
-all	style	1	0	1	100%	1	0
-all	all	8	2	6	75%	1	2
+reviewer	kind	raised	fixed	declined	stale	decline_rate	rework	deferred
+code-review	all	4	1	3	0	75%	0	1
+code-review	missing-case	2	1	1	0	50%	0	0
+code-review	nit	1	0	1	0	100%	0	0
+code-review	test-gap	1	0	1	0	100%	0	1
+codex	all	2	1	1	0	50%	1	1
+codex	test-gap	1	0	1	0	100%	1	1
+codex	missing-case	1	1	0	0	0%	1	0
+fallback	all	1	0	1	0	100%	1	0
+fallback	nit	1	0	1	0	100%	1	0
+unknown	all	1	0	1	0	100%	1	0
+unknown	style	1	0	1	0	100%	1	0
+all	nit	2	0	2	0	100%	1	0
+all	test-gap	2	0	2	0	100%	1	2
+all	missing-case	3	2	1	0	33%	1	0
+all	style	1	0	1	0	100%	1	0
+all	all	8	2	6	0	75%	1	2
```

## flow_reviewers_fails stdout

```diff
-reviewer	kind	raised	fixed	declined	decline_rate	rework	deferred
-all	all	0	0	0	-	0	0
+reviewer	kind	raised	fixed	declined	stale	decline_rate	rework	deferred
+all	all	0	0	0	0	-	0	0
```

## flow_sections_body stdout

```diff
-reviewer	kind	raised	fixed	declined	decline_rate	rework	deferred
-codex	all	1	1	0	0%	0	0
-codex	missing-case	1	1	0	0%	0	0
-fallback	all	1	0	1	100%	0	0
-fallback	nit	1	0	1	100%	0	0
-all	nit	1	0	1	100%	0	0
-all	missing-case	1	1	0	0%	0	0
-all	all	2	1	1	50%	0	0
+reviewer	kind	raised	fixed	declined	stale	decline_rate	rework	deferred
+codex	all	1	1	0	0	0%	0	0
+codex	missing-case	1	1	0	0	0%	0	0
+fallback	all	1	0	1	0	100%	0	0
+fallback	nit	1	0	1	0	100%	0	0
+all	nit	1	0	1	0	100%	0	0
+all	missing-case	1	1	0	0	0%	0	0
+all	all	2	1	1	0	50%	0	0
```

