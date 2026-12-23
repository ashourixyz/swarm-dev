---
story: resume-starts-go
pr: 2340
kind: stage
---

# restart's refused report names no clock read

restart_resume reopens a session through the binary's _resume-start entry (internal/resumestart's Restart), which reads the clock in Go for the report's --seq.
The bash it replaced put `could not read the clock (python3)` after the die line when herdr's refusal printed nothing, as the report-fail stub's does.
So restart-fixtures' restart_report_refused, run against a tag before it, ends that line, on stderr and in its events.tsv line, with herdr's empty output.

## restart_report_refused stderr

```diff
-swarm: restart: herdr did not take s1's resume command, so a herdr restart would drop its guards; its pane is closed: could not read the clock (python3)
+swarm: restart: herdr did not take s1's resume command, so a herdr restart would drop its guards; its pane is closed: 
```

## restart_report_refused file:<root>/proj/.swarm/events.tsv

```diff
-<time>	restart	s1	w:lead	restart: herdr did not take s1's resume command, so a herdr restart would drop its guards; its pane is closed: could not read the clock (python3) ~~ version=<version>
+<time>	restart	s1	w:lead	restart: herdr did not take s1's resume command, so a herdr restart would drop its guards; its pane is closed:  ~~ version=<version>
```
