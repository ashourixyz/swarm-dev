---
story: stopped-line-told
kind: stage
---

# wait --lead prints a stop note told to a running conductor

A review agent's stop note now gets its stopped: line once it is past its grace, even when the tell reached a conductor that still runs.
In fx_lead_prs_stopped, lp-s2's tell reached conduct-e, so it gets the same line as lp-s1, a lead-woken event, and a line in the lead's seen file.

## lead_prs_stopped stdout

```diff
^
 stopped: lp-s1 (the PR's head moved under the review), exit: act on its why as conduct-e's review rule says, or start a conductor for the story and send it the note with swarm.sh tell <conductor> note <root>/proj/.swarm/reviews/lp-s1.stop.md
+stopped: lp-s2 (the brief named another PR), exit: act on its why as conduct-e's review rule says, or start a conductor for the story and send it the note with swarm.sh tell <conductor> note <root>/proj/.swarm/reviews/lp-s2.stop.md
```

```diff
 seen:
 stopped: lp-s1 (the PR's head moved under the review), exit: act on its why as conduct-e's review rule says, or start a conductor for the story and send it the note with swarm.sh tell <conductor> note <root>/proj/.swarm/reviews/lp-s1.stop.md
+stopped: lp-s2 (the brief named another PR), exit: act on its why as conduct-e's review rule says, or start a conductor for the story and send it the note with swarm.sh tell <conductor> note <root>/proj/.swarm/reviews/lp-s2.stop.md
```

## lead_prs_stopped file:<root>/proj/.swarm/events.tsv

```diff
 <time>	lead-woken	lp-s1	w:lead	ok (stopped) ~~ version=<version>
+<time>	lead-woken	lp-s2	w:lead	ok (stopped) ~~ version=<version>
```

## lead_prs_stopped file:<root>/proj/.swarm/lead/seen

```diff
 stopped: lp-s1 (the PR's head moved under the review), exit: act on its why as conduct-e's review rule says, or start a conductor for the story and send it the note with swarm.sh tell <conductor> note <root>/proj/.swarm/reviews/lp-s1.stop.md
+stopped: lp-s2 (the brief named another PR), exit: act on its why as conduct-e's review rule says, or start a conductor for the story and send it the note with swarm.sh tell <conductor> note <root>/proj/.swarm/reviews/lp-s2.stop.md
```
