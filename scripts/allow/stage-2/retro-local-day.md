---
story: retro-local-day
kind: fix
---

# retro's window starts on the tag commit's local day

retro's window used to start on the tag commit's day in the committer's own time zone (`%cs`).
log-finding dates each findings.tsv row in local time, so the window could start a day off the rows.
It now starts on the day the commit's time falls on in local time.

On fx_retro_local_day the tag's commit is dated 2026-11-18T01:00:00+13:00, and retro runs with TZ=UTC, where that is 2026-11-17.
So the first line names 2026-11-17, and the findings section lists the out-of-scope decline logged that day.
The recurring section names the same new day in its none line.
No other line, file or exit changes.
The fixture is in tests/diff_fixtures_retro_cmd.sh.

## retro_local_day stdout

```diff
-retro since v0.1.0: from 2026-11-18, the day of its commit
+retro since v0.1.0: from 2026-11-17, the day of its commit
```

```diff
-no out-of-scope or deferred findings open since v0.1.0
+out-of-scope 2026-11-17 docs o/r#1: logged on the local day of the tag
```

```diff
-no recurring kind without a check: none was fixed on 3 or more PRs since 2026-11-18 and lacks a merged checks: story
+no recurring kind without a check: none was fixed on 3 or more PRs since 2026-11-17 and lacks a merged checks: story
```
