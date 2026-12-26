---
story: log-finding-stale
kind: stage
---

# log-finding takes --stale, and the review brief says when to use it

`swarm.sh log-finding --stale "<why>"` logs a finding the code had already fixed when review raised it, with the outcome `stale`.
The usage text names the flag, and the review brief gains one line that tells the review agent to use it.
Every fixture below that prints or sends a review brief shows that line.

## usage stdout

```diff
-#   swarm.sh log-finding [--declined <reason> [--because <why>] | --filed] [--reviewer <who>] [--round <n>] <kind> <pr-url> <text>  log one review finding that was fixed (or, --declined, declined for <reason>: out-of-scope, nit, wrong or deferred, with --because the builder's own reason in one line; or, --filed, a declined out-of-scope or deferred one filed as a story, so next stops offering it), by its kind and the reviewer that raised it: codex, fallback, code-review, ci, conductor, lead, skeptic, critic, split-critic, or escaped for a defect found after its PR merged, and with --round the review round it came from, 0 for a plan or board PR (the outer loop)
+#   swarm.sh log-finding [--declined <reason> [--because <why>] | --filed | --stale <why>] [--reviewer <who>] [--round <n>] <kind> <pr-url> <text>  log one review finding that was fixed (or, --declined, declined for <reason>: out-of-scope, nit, wrong or deferred, with --because the builder's own reason in one line; or, --filed, a declined out-of-scope or deferred one filed as a story, so next stops offering it; or, --stale, one the code had already fixed when it was raised, and <why> in one line), by its kind and the reviewer that raised it: codex, fallback, code-review, ci, conductor, lead, skeptic, critic, split-critic, or escaped for a defect found after its PR merged, and with --round the review round it came from, 0 for a plan or board PR (the outer loop)
```

## log_finding stderr

```diff
-swarm: usage: swarm.sh log-finding [--declined <reason> [--because <why>] | --filed] [--reviewer <who>] [--round <n>] <kind> <pr-url> <one line>
-swarm: usage: swarm.sh log-finding [--declined <reason> [--because <why>] | --filed] [--reviewer <who>] [--round <n>] <kind> <pr-url> <one line>
-swarm: usage: swarm.sh log-finding [--declined <reason> [--because <why>] | --filed] [--reviewer <who>] [--round <n>] <kind> <pr-url> <one line>
+swarm: usage: swarm.sh log-finding [--declined <reason> [--because <why>] | --filed | --stale <why>] [--reviewer <who>] [--round <n>] <kind> <pr-url> <one line>
+swarm: usage: swarm.sh log-finding [--declined <reason> [--because <why>] | --filed | --stale <why>] [--reviewer <who>] [--round <n>] <kind> <pr-url> <one line>
+swarm: usage: swarm.sh log-finding [--declined <reason> [--because <why>] | --filed | --stale <why>] [--reviewer <who>] [--round <n>] <kind> <pr-url> <one line>
```

## log_finding file:<root>/proj/.swarm/events.tsv

```diff
-<time>	log-finding	k o/r#8	-	usage: swarm.sh log-finding [--declined <reason> [--because <why>] | --filed] [--reviewer <who>] [--round <n>] <kind> <pr-url> <one line> ~~ version=<version>
-<time>	log-finding	k o/r#8	-	usage: swarm.sh log-finding [--declined <reason> [--because <why>] | --filed] [--reviewer <who>] [--round <n>] <kind> <pr-url> <one line> ~~ version=<version>
-<time>	log-finding	-	-	usage: swarm.sh log-finding [--declined <reason> [--because <why>] | --filed] [--reviewer <who>] [--round <n>] <kind> <pr-url> <one line> ~~ version=<version>
+<time>	log-finding	k o/r#8	-	usage: swarm.sh log-finding [--declined <reason> [--because <why>] | --filed | --stale <why>] [--reviewer <who>] [--round <n>] <kind> <pr-url> <one line> ~~ version=<version>
+<time>	log-finding	k o/r#8	-	usage: swarm.sh log-finding [--declined <reason> [--because <why>] | --filed | --stale <why>] [--reviewer <who>] [--round <n>] <kind> <pr-url> <one line> ~~ version=<version>
+<time>	log-finding	-	-	usage: swarm.sh log-finding [--declined <reason> [--because <why>] | --filed | --stale <why>] [--reviewer <who>] [--round <n>] <kind> <pr-url> <one line> ~~ version=<version>
```

## rules_review_agent stdout

```diff
     SWARM_PROJECT=<root>/proj <tree>/bin/swarm.sh log-finding --declined <reason> --reviewer <who> --round <n> <kind> <PR URL> "<the finding, and why it was declined>"
 
+A finding the code had already fixed when it was raised is logged with `--stale "<why>"` in place of `--declined <reason>`.
+
```

## login_review_auth file:<root>/proj/.swarm/briefs/review-s.md

```diff
+A finding the code had already fixed when it was raised is logged with `--stale "<why>"` in place of `--declined <reason>`.
+
 <n> is the review round the finding came from on a story PR: the n-th review of the PR is round n,
```

## login_review_running file:<root>/proj/.swarm/briefs/review-s.md

```diff
+A finding the code had already fixed when it was raised is logged with `--stale "<why>"` in place of `--declined <reason>`.
+
 <n> is the review round the finding came from on a story PR: the n-th review of the PR is round n,
```

## project_rules_review stdout

```diff
+A finding the code had already fixed when it was raised is logged with `--stale "<why>"` in place of `--declined <reason>`.
+
 <n> is the review round the finding came from on a story PR: the n-th review of the PR is round n,
```

## project_rules_review_no_rules stdout

```diff
+A finding the code had already fixed when it was raised is logged with `--stale "<why>"` in place of `--declined <reason>`.
+
 <n> is the review round the finding came from on a story PR: the n-th review of the PR is round n,
```

## review_brief_body stdout

```diff
+A finding the code had already fixed when it was raised is logged with `--stale "<why>"` in place of `--declined <reason>`.
+
 <n> is the review round the finding came from on a story PR: the n-th review of the PR is round n,
```

## review_brief_codex_minutes stdout

```diff
+A finding the code had already fixed when it was raised is logged with `--stale "<why>"` in place of `--declined <reason>`.
+
 <n> is the review round the finding came from on a story PR: the n-th review of the PR is round n,
```

## review_brief_fix_main stdout

```diff
+A finding the code had already fixed when it was raised is logged with `--stale "<why>"` in place of `--declined <reason>`.
+
 <n> is the review round the finding came from on a story PR: the n-th review of the PR is round n,
```

## review_brief_repo stdout

```diff
+A finding the code had already fixed when it was raised is logged with `--stale "<why>"` in place of `--declined <reason>`.
+
 <n> is the review round the finding came from on a story PR: the n-th review of the PR is round n,
```

## review_brief_risk_high stdout

```diff
+A finding the code had already fixed when it was raised is logged with `--stale "<why>"` in place of `--declined <reason>`.
+
 <n> is the review round the finding came from on a story PR: the n-th review of the PR is round n,
```

## review_brief_space stdout

```diff
+A finding the code had already fixed when it was raised is logged with `--stale "<why>"` in place of `--declined <reason>`.
+
 <n> is the review round the finding came from on a story PR: the n-th review of the PR is round n,
```

## review_brief_stacked stdout

```diff
+A finding the code had already fixed when it was raised is logged with `--stale "<why>"` in place of `--declined <reason>`.
+
 <n> is the review round the finding came from on a story PR: the n-th review of the PR is round n,
```

## review_start_body file:<root>/proj/.swarm/briefs/review-s.md

```diff
+A finding the code had already fixed when it was raised is logged with `--stale "<why>"` in place of `--declined <reason>`.
+
 <n> is the review round the finding came from on a story PR: the n-th review of the PR is round n,
```

## review_start_dies file:<root>/proj/.swarm/briefs/review-s.md

```diff
+A finding the code had already fixed when it was raised is logged with `--stale "<why>"` in place of `--declined <reason>`.
+
 <n> is the review round the finding came from on a story PR: the n-th review of the PR is round n,
```

## review_start_failed_body file:<root>/proj/.swarm/briefs/review-s.md

```diff
+A finding the code had already fixed when it was raised is logged with `--stale "<why>"` in place of `--declined <reason>`.
+
 <n> is the review round the finding came from on a story PR: the n-th review of the PR is round n,
```

## review_start_retry file:<root>/proj/.swarm/briefs/review-s.md

```diff
+A finding the code had already fixed when it was raised is logged with `--stale "<why>"` in place of `--declined <reason>`.
+
 <n> is the review round the finding came from on a story PR: the n-th review of the PR is round n,
```

## review_start_unclear file:<root>/proj/.swarm/briefs/review-s.md

```diff
+A finding the code had already fixed when it was raised is logged with `--stale "<why>"` in place of `--declined <reason>`.
+
 <n> is the review round the finding came from on a story PR: the n-th review of the PR is round n,
```

## rules_review_builder_codex_off stdout

```diff
+A finding the code had already fixed when it was raised is logged with `--stale "<why>"` in place of `--declined <reason>`.
+
 <n> is the review round the finding came from on a story PR: the n-th review of the PR is round n,
```

## rules_review_codex_off stdout

```diff
+A finding the code had already fixed when it was raised is logged with `--stale "<why>"` in place of `--declined <reason>`.
+
 <n> is the review round the finding came from on a story PR: the n-th review of the PR is round n,
```

## rules_review_demote_r1 stdout

```diff
+A finding the code had already fixed when it was raised is logged with `--stale "<why>"` in place of `--declined <reason>`.
+
 <n> is the review round the finding came from on a story PR: the n-th review of the PR is round n,
```

## rules_review_demote_r2 stdout

```diff
+A finding the code had already fixed when it was raised is logged with `--stale "<why>"` in place of `--declined <reason>`.
+
 <n> is the review round the finding came from on a story PR: the n-th review of the PR is round n,
```

## rules_review_ladder stdout

```diff
+A finding the code had already fixed when it was raised is logged with `--stale "<why>"` in place of `--declined <reason>`.
+
 <n> is the review round the finding came from on a story PR: the n-th review of the PR is round n,
```

## rules_review_r1 stdout

```diff
+A finding the code had already fixed when it was raised is logged with `--stale "<why>"` in place of `--declined <reason>`.
+
 <n> is the review round the finding came from on a story PR: the n-th review of the PR is round n,
```

## rules_review_r2 stdout

```diff
+A finding the code had already fixed when it was raised is logged with `--stale "<why>"` in place of `--declined <reason>`.
+
 <n> is the review round the finding came from on a story PR: the n-th review of the PR is round n,
```

## rules_review_verify_r1 stdout

```diff
+A finding the code had already fixed when it was raised is logged with `--stale "<why>"` in place of `--declined <reason>`.
+
 <n> is the review round the finding came from on a story PR: the n-th review of the PR is round n,
```

## rules_review_verify_r2 stdout

```diff
+A finding the code had already fixed when it was raised is logged with `--stale "<why>"` in place of `--declined <reason>`.
+
 <n> is the review round the finding came from on a story PR: the n-th review of the PR is round n,
```

## start_review_agent file:<root>/proj/.swarm/briefs/review-s.md

```diff
+A finding the code had already fixed when it was raised is logged with `--stale "<why>"` in place of `--declined <reason>`.
+
 <n> is the review round the finding came from on a story PR: the n-th review of the PR is round n,
```
