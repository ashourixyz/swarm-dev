---
story: fail-line-check
kind: fix
---

# review-agent's start brief lists the PR's new tests with no FAIL line

At its start, review-agent reads the PR's body (`gh pr view <PR URL> --json body`) and, when that read gives JSON, its diff (`gh pr diff <PR URL>`), and runs faillines.Unchecked over them.
It puts a paragraph before the brief's green step: each new test whose FAIL line the body lacks, or a line saying the check could not run and why.
The start fixtures' gh answers no body read, so each brief gets the could-not-run line, and each run makes one more gh call, which gh-calls.tsv logs.
`_review-brief` reads no PR, and its fixtures are unchanged.

## clash_review_agent_apart file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh review-agent	pr view	graphql	-	0
+<time>	-	swarm.sh review-agent	pr view	graphql	-	0
```

## clash_review_agent_apart calls:fg

```diff
 herdr agent list
 herdr agent list
 herdr agent list
 herdr agent list
 herdr agent list
+gh pr view https://github.com/o/proj/pull/7 --json body
```

## login_review_auth files

```diff
 written <root>/proj/.swarm/events.tsv
+written <root>/proj/.swarm/gh-calls.tsv
```

## login_review_auth file:<root>/proj/.swarm/briefs/review-s.md

```diff
 line>`, then stop. When --next refuses any other way, stop with what it printed, as above.
+
+FAIL lines: the check for new tests with no FAIL line in the PR body could not run at this start: gh pr view gave no JSON body; the green step's `swarm.sh findings` checks them again.
```

## login_review_auth file:<root>/proj/.swarm/gh-calls.tsv

```diff
^
+<time>	-	swarm.sh review-agent	pr view	graphql	-	0
```

## login_review_auth calls:fg

```diff
 herdr agent list
 herdr agent list
 herdr agent list
 herdr agent list
 herdr agent list
+gh pr view https://github.com/o/svc/pull/1 --json body
```

## review_start_body file:<root>/proj/.swarm/briefs/review-s.md

```diff
 line>`, then stop. When --next refuses any other way, stop with what it printed, as above.
+
+FAIL lines: the check for new tests with no FAIL line in the PR body could not run at this start: gh pr view gave no JSON body; the green step's `swarm.sh findings` checks them again.
```

## review_start_body file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh review-agent	pr view	graphql	-	0
+<time>	-	swarm.sh review-agent	pr view	graphql	-	0
```

## review_start_body calls:fg

```diff
 herdr agent list
 herdr agent list
 herdr agent list
 herdr agent list
+gh pr view https://github.com/o/proj/pull/7 --json body
```

## start_review_agent files

```diff
 written <root>/proj/.swarm/events.tsv
+written <root>/proj/.swarm/gh-calls.tsv
```

## start_review_agent file:<root>/proj/.swarm/briefs/review-s.md

```diff
 line>`, then stop. When --next refuses any other way, stop with what it printed, as above.
+
+FAIL lines: the check for new tests with no FAIL line in the PR body could not run at this start: gh pr view gave no JSON body; the green step's `swarm.sh findings` checks them again.
```

## start_review_agent file:<root>/proj/.swarm/gh-calls.tsv

```diff
^
+<time>	-	swarm.sh review-agent	pr view	graphql	-	0
```

## start_review_agent calls:fg

```diff
 herdr agent list
 herdr agent list
 herdr agent list
 herdr agent list
 herdr agent list
+gh pr view https://github.com/o/proj/pull/7 --json body
```

## login_review_running files

```diff
 written <root>/proj/.swarm/events.tsv
+written <root>/proj/.swarm/gh-calls.tsv
```

## login_review_running file:<root>/proj/.swarm/briefs/review-s.md

```diff
 line>`, then stop. When --next refuses any other way, stop with what it printed, as above.
+
+FAIL lines: the check for new tests with no FAIL line in the PR body could not run at this start: gh pr view gave no JSON body; the green step's `swarm.sh findings` checks them again.
```

## login_review_running file:<root>/proj/.swarm/gh-calls.tsv

```diff
^
+<time>	-	swarm.sh review-agent	pr view	graphql	-	0
```

## login_review_running calls:fg

```diff
 herdr agent list
 herdr agent list
 herdr agent list
 herdr agent list
 herdr agent list
+gh pr view https://github.com/o/svc/pull/1 --json body
```

## review_start_dies file:<root>/proj/.swarm/briefs/review-s.md

```diff
 line>`, then stop. When --next refuses any other way, stop with what it printed, as above.
+
+FAIL lines: the check for new tests with no FAIL line in the PR body could not run at this start: gh pr view gave no JSON body; the green step's `swarm.sh findings` checks them again.
```

## review_start_dies file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh review-agent	pr view	graphql	-	0
+<time>	-	swarm.sh review-agent	pr view	graphql	-	0
```

## review_start_dies calls:fg

```diff
 herdr agent list
 herdr agent list
 herdr agent list
 herdr agent list
+gh pr view https://github.com/o/proj/pull/7 --json body
```

## review_start_failed_body file:<root>/proj/.swarm/briefs/review-s.md

```diff
 line>`, then stop. When --next refuses any other way, stop with what it printed, as above.
+
+FAIL lines: the check for new tests with no FAIL line in the PR body could not run at this start: gh pr view gave no JSON body; the green step's `swarm.sh findings` checks them again.
```

## review_start_failed_body file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh review-agent	pr view	graphql	-	0
 <time>	-	swarm.sh review-agent	pr view	graphql	-	0
+<time>	-	swarm.sh review-agent	pr view	graphql	-	0
+<time>	-	swarm.sh review-agent	pr view	graphql	-	0
```

## review_start_failed_body calls:fg

```diff
^
 gh pr view https://github.com/o/proj/pull/7 --json headRefOid --jq .headRefOid
 herdr agent list
 herdr agent list
 herdr agent list
 herdr agent list
+gh pr view https://github.com/o/proj/pull/7 --json body
```

## review_start_retry file:<root>/proj/.swarm/briefs/review-s.md

```diff
 line>`, then stop. When --next refuses any other way, stop with what it printed, as above.
+
+FAIL lines: the check for new tests with no FAIL line in the PR body could not run at this start: gh pr view gave no JSON body; the green step's `swarm.sh findings` checks them again.
```

## review_start_retry file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh review-agent	pr view	graphql	-	0
+<time>	-	swarm.sh review-agent	pr view	graphql	-	0
```

## review_start_retry calls:fg

```diff
 herdr agent list
 herdr agent list
 herdr agent list
 herdr agent list
+gh pr view https://github.com/o/proj/pull/7 --json body
```

## review_start_unclear file:<root>/proj/.swarm/briefs/review-s.md

```diff
 line>`, then stop. When --next refuses any other way, stop with what it printed, as above.
+
+FAIL lines: the check for new tests with no FAIL line in the PR body could not run at this start: gh pr view gave no JSON body; the green step's `swarm.sh findings` checks them again.
```

## review_start_unclear file:<root>/proj/.swarm/gh-calls.tsv

```diff
 <time>	-	swarm.sh review-agent	pr view	graphql	-	0
+<time>	-	swarm.sh review-agent	pr view	graphql	-	0
```

## review_start_unclear calls:fg

```diff
 herdr agent list
 herdr agent list
 herdr agent list
 herdr agent list
+gh pr view https://github.com/o/proj/pull/7 --json body
```
