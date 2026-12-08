---
story: handover-keep-list
pr: 1543
kind: fix
---

# handover copies only the records it lists, and names every other file as skipped

handover's copy of `.swarm/` and of the memory folder is now an allowlist: `KEEP` and `KEEP_MEMORY` in `bin/lib/handover.py`.
It runs main's checks first, in main's order and with main's reasons, so every skipped line main writes is still written.
A regular file that passes them and matches no entry is skipped and never opened, with the line `not a record handover copies, so it was not read; copy it by hand if the new machine needs it`.
Each unknown file gets a line of its own.
The fixtures are in `tests/diff_fixtures_handover.sh`.
Their `.swarm/` holds an unknown file at the top (`aws-export`), `x.cfg` in each kept folder, `aws-export.json` in the epic's plan folder and in `gh-cache/o--r/pulls/`, `aws-export.md` beside the epic's planner briefs and in `inbox/`, and `aws-export.log` in `closing/`.
The memory folder holds `settings.json`, which is not a note.

So in each fixture: the summary line counts the new skipped paths, the unknown files are no longer written, and `RESTORE.md` gains one line for each.
Every line main's `RESTORE.md` has is still there: each hunk there only adds lines.
swarm.sh's usage line for handover now says swarm/ holds only the records swarm.sh writes.

## handover stdout

```diff
-handover: wrote <root>/h (swarm/, board.patch, snapshot.md, RESTORE.md, memory/); 2 session logs left out, 17 paths skipped
+handover: wrote <root>/h (swarm/, board.patch, snapshot.md, RESTORE.md, memory/); 2 session logs left out, 63 paths skipped
```

## handover files

```diff
-written <root>/h/memory/settings.json
```

```diff
-written <root>/h/swarm/2025-12-01-old/x.cfg
```

```diff
-written <root>/h/swarm/2026-01-02-big/x.cfg
```

```diff
-written <root>/h/swarm/aws-export
```

```diff
-written <root>/h/swarm/board-state/epics/x.cfg
```

```diff
-written <root>/h/swarm/board-state/stories/x.cfg
```

```diff
-written <root>/h/swarm/briefs/2025-12-01-old/x.cfg
-written <root>/h/swarm/briefs/e1/aws-export.md
```

```diff
-written <root>/h/swarm/briefs/e1/x.cfg
```

```diff
-written <root>/h/swarm/briefs/fallback/x.cfg
```

```diff
-written <root>/h/swarm/briefs/x.cfg
-written <root>/h/swarm/closing/aws-export.log
```

```diff
-written <root>/h/swarm/closing/x.cfg
```

```diff
-written <root>/h/swarm/codex/x.cfg
```

```diff
-written <root>/h/swarm/e1/aws-export.json
```

```diff
-written <root>/h/swarm/e1/started/x.cfg
```

```diff
-written <root>/h/swarm/e1/x.cfg
```

```diff
-written <root>/h/swarm/epic-e1/x.cfg
```

```diff
-written <root>/h/swarm/escalated/x.cfg
```

```diff
-written <root>/h/swarm/gh-cache/o--r/attempts/x.cfg
```

```diff
-written <root>/h/swarm/gh-cache/o--r/commits/x.cfg
```

```diff
-written <root>/h/swarm/gh-cache/o--r/created/x.cfg
```

```diff
-written <root>/h/swarm/gh-cache/o--r/head/x.cfg
```

```diff
-written <root>/h/swarm/gh-cache/o--r/jobs/x.cfg
```

```diff
-written <root>/h/swarm/gh-cache/o--r/logs/x.cfg
```

```diff
-written <root>/h/swarm/gh-cache/o--r/non-fix/x.cfg
```

```diff
-written <root>/h/swarm/gh-cache/o--r/pulls/aws-export.json
-written <root>/h/swarm/gh-cache/o--r/pulls/x.cfg
```

```diff
-written <root>/h/swarm/gh-cache/o--r/runs/x.cfg
-written <root>/h/swarm/gh-cache/o--r/x.cfg
```

```diff
-written <root>/h/swarm/gh-etag/x.cfg
```

```diff
-written <root>/h/swarm/hld-big/x.cfg
```

```diff
-written <root>/h/swarm/hld-old/x.cfg
-written <root>/h/swarm/inbox/aws-export.md
```

```diff
-written <root>/h/swarm/inbox/x.cfg
```

```diff
-written <root>/h/swarm/lead/manual/x.cfg
```

```diff
-written <root>/h/swarm/lead/resume/x.cfg
```

```diff
-written <root>/h/swarm/lead/x.cfg
```

```diff
-written <root>/h/swarm/optimise/x.cfg
```

```diff
-written <root>/h/swarm/panes/x.cfg
```

```diff
-written <root>/h/swarm/poll-cache/x.cfg
```

```diff
-written <root>/h/swarm/restack/x.cfg
```

```diff
-written <root>/h/swarm/reviews/fallback/x.cfg
```

```diff
-written <root>/h/swarm/reviews/x.cfg
```

```diff
-written <root>/h/swarm/tells/x.cfg
```

```diff
-written <root>/h/swarm/versions/x.cfg
```

## handover file:<root>/h/RESTORE.md

```diff
 - swarm/auto-mode-done: this machine's word that auto mode's setup ran: run /auto-mode-setup on the new one, then swarm.sh init --auto-mode-done
+- swarm/aws-export: not a record handover copies, so it was not read; copy it by hand if the new machine needs it
```

```diff
 - swarm/link-file: not a regular file
+- swarm/2025-12-01-old/x.cfg: not a record handover copies, so it was not read; copy it by hand if the new machine needs it
+- swarm/2026-01-02-big/x.cfg: not a record handover copies, so it was not read; copy it by hand if the new machine needs it
+- swarm/board-state/epics/x.cfg: not a record handover copies, so it was not read; copy it by hand if the new machine needs it
+- swarm/board-state/stories/x.cfg: not a record handover copies, so it was not read; copy it by hand if the new machine needs it
```

```diff
 - swarm/briefs/x-token.md: its name looks like a credential, so it was not read
+- swarm/briefs/x.cfg: not a record handover copies, so it was not read; copy it by hand if the new machine needs it
+- swarm/briefs/2025-12-01-old/x.cfg: not a record handover copies, so it was not read; copy it by hand if the new machine needs it
+- swarm/briefs/e1/aws-export.md: not a record handover copies, so it was not read; copy it by hand if the new machine needs it
+- swarm/briefs/e1/x.cfg: not a record handover copies, so it was not read; copy it by hand if the new machine needs it
+- swarm/briefs/fallback/x.cfg: not a record handover copies, so it was not read; copy it by hand if the new machine needs it
+- swarm/closing/aws-export.log: not a record handover copies, so it was not read; copy it by hand if the new machine needs it
```

```diff
 - swarm/closing/review-s1.pid: a process id on this machine
+- swarm/closing/x.cfg: not a record handover copies, so it was not read; copy it by hand if the new machine needs it
+- swarm/codex/x.cfg: not a record handover copies, so it was not read; copy it by hand if the new machine needs it
+- swarm/e1/aws-export.json: not a record handover copies, so it was not read; copy it by hand if the new machine needs it
```

```diff
 - swarm/e1/aws-key.json: its name looks like a credential, so it was not read
+- swarm/e1/x.cfg: not a record handover copies, so it was not read; copy it by hand if the new machine needs it
+- swarm/e1/started/x.cfg: not a record handover copies, so it was not read; copy it by hand if the new machine needs it
+- swarm/epic-e1/x.cfg: not a record handover copies, so it was not read; copy it by hand if the new machine needs it
+- swarm/escalated/x.cfg: not a record handover copies, so it was not read; copy it by hand if the new machine needs it
+- swarm/gh-cache/o--r/x.cfg: not a record handover copies, so it was not read; copy it by hand if the new machine needs it
+- swarm/gh-cache/o--r/attempts/x.cfg: not a record handover copies, so it was not read; copy it by hand if the new machine needs it
+- swarm/gh-cache/o--r/commits/x.cfg: not a record handover copies, so it was not read; copy it by hand if the new machine needs it
+- swarm/gh-cache/o--r/created/x.cfg: not a record handover copies, so it was not read; copy it by hand if the new machine needs it
+- swarm/gh-cache/o--r/head/x.cfg: not a record handover copies, so it was not read; copy it by hand if the new machine needs it
+- swarm/gh-cache/o--r/jobs/x.cfg: not a record handover copies, so it was not read; copy it by hand if the new machine needs it
+- swarm/gh-cache/o--r/logs/x.cfg: not a record handover copies, so it was not read; copy it by hand if the new machine needs it
+- swarm/gh-cache/o--r/non-fix/x.cfg: not a record handover copies, so it was not read; copy it by hand if the new machine needs it
+- swarm/gh-cache/o--r/pulls/aws-export.json: not a record handover copies, so it was not read; copy it by hand if the new machine needs it
+- swarm/gh-cache/o--r/pulls/x.cfg: not a record handover copies, so it was not read; copy it by hand if the new machine needs it
+- swarm/gh-cache/o--r/runs/x.cfg: not a record handover copies, so it was not read; copy it by hand if the new machine needs it
+- swarm/gh-etag/x.cfg: not a record handover copies, so it was not read; copy it by hand if the new machine needs it
+- swarm/hld-big/x.cfg: not a record handover copies, so it was not read; copy it by hand if the new machine needs it
+- swarm/hld-old/x.cfg: not a record handover copies, so it was not read; copy it by hand if the new machine needs it
+- swarm/inbox/aws-export.md: not a record handover copies, so it was not read; copy it by hand if the new machine needs it
+- swarm/inbox/x.cfg: not a record handover copies, so it was not read; copy it by hand if the new machine needs it
```

```diff
 - swarm/lead/workspace: this machine's herdr workspace id for the lead
+- swarm/lead/x.cfg: not a record handover copies, so it was not read; copy it by hand if the new machine needs it
+- swarm/lead/manual/x.cfg: not a record handover copies, so it was not read; copy it by hand if the new machine needs it
+- swarm/lead/resume/x.cfg: not a record handover copies, so it was not read; copy it by hand if the new machine needs it
+- swarm/optimise/x.cfg: not a record handover copies, so it was not read; copy it by hand if the new machine needs it
```

```diff
 - swarm/panes/review-s1.lock: this machine's lock
+- swarm/panes/x.cfg: not a record handover copies, so it was not read; copy it by hand if the new machine needs it
+- swarm/poll-cache/x.cfg: not a record handover copies, so it was not read; copy it by hand if the new machine needs it
+- swarm/restack/x.cfg: not a record handover copies, so it was not read; copy it by hand if the new machine needs it
+- swarm/reviews/x.cfg: not a record handover copies, so it was not read; copy it by hand if the new machine needs it
+- swarm/reviews/fallback/x.cfg: not a record handover copies, so it was not read; copy it by hand if the new machine needs it
+- swarm/tells/x.cfg: not a record handover copies, so it was not read; copy it by hand if the new machine needs it
+- swarm/versions/x.cfg: not a record handover copies, so it was not read; copy it by hand if the new machine needs it
+- memory/settings.json: not a record handover copies, so it was not read; copy it by hand if the new machine needs it
```

## handover_gh_down stdout

```diff
-handover: wrote <root>/h (swarm/, board.patch, snapshot.md, RESTORE.md, memory/); 2 session logs left out, 17 paths skipped
+handover: wrote <root>/h (swarm/, board.patch, snapshot.md, RESTORE.md, memory/); 2 session logs left out, 63 paths skipped
```

## handover_gh_down files

```diff
-written <root>/h/memory/settings.json
```

```diff
-written <root>/h/swarm/2025-12-01-old/x.cfg
```

```diff
-written <root>/h/swarm/2026-01-02-big/x.cfg
```

```diff
-written <root>/h/swarm/aws-export
```

```diff
-written <root>/h/swarm/board-state/epics/x.cfg
```

```diff
-written <root>/h/swarm/board-state/stories/x.cfg
```

```diff
-written <root>/h/swarm/briefs/2025-12-01-old/x.cfg
-written <root>/h/swarm/briefs/e1/aws-export.md
```

```diff
-written <root>/h/swarm/briefs/e1/x.cfg
```

```diff
-written <root>/h/swarm/briefs/fallback/x.cfg
```

```diff
-written <root>/h/swarm/briefs/x.cfg
-written <root>/h/swarm/closing/aws-export.log
```

```diff
-written <root>/h/swarm/closing/x.cfg
```

```diff
-written <root>/h/swarm/codex/x.cfg
```

```diff
-written <root>/h/swarm/e1/aws-export.json
```

```diff
-written <root>/h/swarm/e1/started/x.cfg
```

```diff
-written <root>/h/swarm/e1/x.cfg
```

```diff
-written <root>/h/swarm/epic-e1/x.cfg
```

```diff
-written <root>/h/swarm/escalated/x.cfg
```

```diff
-written <root>/h/swarm/gh-cache/o--r/attempts/x.cfg
```

```diff
-written <root>/h/swarm/gh-cache/o--r/commits/x.cfg
```

```diff
-written <root>/h/swarm/gh-cache/o--r/created/x.cfg
```

```diff
-written <root>/h/swarm/gh-cache/o--r/head/x.cfg
```

```diff
-written <root>/h/swarm/gh-cache/o--r/jobs/x.cfg
```

```diff
-written <root>/h/swarm/gh-cache/o--r/logs/x.cfg
```

```diff
-written <root>/h/swarm/gh-cache/o--r/non-fix/x.cfg
```

```diff
-written <root>/h/swarm/gh-cache/o--r/pulls/aws-export.json
-written <root>/h/swarm/gh-cache/o--r/pulls/x.cfg
```

```diff
-written <root>/h/swarm/gh-cache/o--r/runs/x.cfg
-written <root>/h/swarm/gh-cache/o--r/x.cfg
```

```diff
-written <root>/h/swarm/gh-etag/x.cfg
```

```diff
-written <root>/h/swarm/hld-big/x.cfg
```

```diff
-written <root>/h/swarm/hld-old/x.cfg
-written <root>/h/swarm/inbox/aws-export.md
```

```diff
-written <root>/h/swarm/inbox/x.cfg
```

```diff
-written <root>/h/swarm/lead/manual/x.cfg
```

```diff
-written <root>/h/swarm/lead/resume/x.cfg
```

```diff
-written <root>/h/swarm/lead/x.cfg
```

```diff
-written <root>/h/swarm/optimise/x.cfg
```

```diff
-written <root>/h/swarm/panes/x.cfg
```

```diff
-written <root>/h/swarm/poll-cache/x.cfg
```

```diff
-written <root>/h/swarm/restack/x.cfg
```

```diff
-written <root>/h/swarm/reviews/fallback/x.cfg
```

```diff
-written <root>/h/swarm/reviews/x.cfg
```

```diff
-written <root>/h/swarm/tells/x.cfg
```

```diff
-written <root>/h/swarm/versions/x.cfg
```

## handover_gh_down file:<root>/h/RESTORE.md

```diff
 - swarm/auto-mode-done: this machine's word that auto mode's setup ran: run /auto-mode-setup on the new one, then swarm.sh init --auto-mode-done
+- swarm/aws-export: not a record handover copies, so it was not read; copy it by hand if the new machine needs it
```

```diff
 - swarm/link-file: not a regular file
+- swarm/2025-12-01-old/x.cfg: not a record handover copies, so it was not read; copy it by hand if the new machine needs it
+- swarm/2026-01-02-big/x.cfg: not a record handover copies, so it was not read; copy it by hand if the new machine needs it
+- swarm/board-state/epics/x.cfg: not a record handover copies, so it was not read; copy it by hand if the new machine needs it
+- swarm/board-state/stories/x.cfg: not a record handover copies, so it was not read; copy it by hand if the new machine needs it
```

```diff
 - swarm/briefs/x-token.md: its name looks like a credential, so it was not read
+- swarm/briefs/x.cfg: not a record handover copies, so it was not read; copy it by hand if the new machine needs it
+- swarm/briefs/2025-12-01-old/x.cfg: not a record handover copies, so it was not read; copy it by hand if the new machine needs it
+- swarm/briefs/e1/aws-export.md: not a record handover copies, so it was not read; copy it by hand if the new machine needs it
+- swarm/briefs/e1/x.cfg: not a record handover copies, so it was not read; copy it by hand if the new machine needs it
+- swarm/briefs/fallback/x.cfg: not a record handover copies, so it was not read; copy it by hand if the new machine needs it
+- swarm/closing/aws-export.log: not a record handover copies, so it was not read; copy it by hand if the new machine needs it
```

```diff
 - swarm/closing/review-s1.pid: a process id on this machine
+- swarm/closing/x.cfg: not a record handover copies, so it was not read; copy it by hand if the new machine needs it
+- swarm/codex/x.cfg: not a record handover copies, so it was not read; copy it by hand if the new machine needs it
+- swarm/e1/aws-export.json: not a record handover copies, so it was not read; copy it by hand if the new machine needs it
```

```diff
 - swarm/e1/aws-key.json: its name looks like a credential, so it was not read
+- swarm/e1/x.cfg: not a record handover copies, so it was not read; copy it by hand if the new machine needs it
+- swarm/e1/started/x.cfg: not a record handover copies, so it was not read; copy it by hand if the new machine needs it
+- swarm/epic-e1/x.cfg: not a record handover copies, so it was not read; copy it by hand if the new machine needs it
+- swarm/escalated/x.cfg: not a record handover copies, so it was not read; copy it by hand if the new machine needs it
+- swarm/gh-cache/o--r/x.cfg: not a record handover copies, so it was not read; copy it by hand if the new machine needs it
+- swarm/gh-cache/o--r/attempts/x.cfg: not a record handover copies, so it was not read; copy it by hand if the new machine needs it
+- swarm/gh-cache/o--r/commits/x.cfg: not a record handover copies, so it was not read; copy it by hand if the new machine needs it
+- swarm/gh-cache/o--r/created/x.cfg: not a record handover copies, so it was not read; copy it by hand if the new machine needs it
+- swarm/gh-cache/o--r/head/x.cfg: not a record handover copies, so it was not read; copy it by hand if the new machine needs it
+- swarm/gh-cache/o--r/jobs/x.cfg: not a record handover copies, so it was not read; copy it by hand if the new machine needs it
+- swarm/gh-cache/o--r/logs/x.cfg: not a record handover copies, so it was not read; copy it by hand if the new machine needs it
+- swarm/gh-cache/o--r/non-fix/x.cfg: not a record handover copies, so it was not read; copy it by hand if the new machine needs it
+- swarm/gh-cache/o--r/pulls/aws-export.json: not a record handover copies, so it was not read; copy it by hand if the new machine needs it
+- swarm/gh-cache/o--r/pulls/x.cfg: not a record handover copies, so it was not read; copy it by hand if the new machine needs it
+- swarm/gh-cache/o--r/runs/x.cfg: not a record handover copies, so it was not read; copy it by hand if the new machine needs it
+- swarm/gh-etag/x.cfg: not a record handover copies, so it was not read; copy it by hand if the new machine needs it
+- swarm/hld-big/x.cfg: not a record handover copies, so it was not read; copy it by hand if the new machine needs it
+- swarm/hld-old/x.cfg: not a record handover copies, so it was not read; copy it by hand if the new machine needs it
+- swarm/inbox/aws-export.md: not a record handover copies, so it was not read; copy it by hand if the new machine needs it
+- swarm/inbox/x.cfg: not a record handover copies, so it was not read; copy it by hand if the new machine needs it
```

```diff
 - swarm/lead/workspace: this machine's herdr workspace id for the lead
+- swarm/lead/x.cfg: not a record handover copies, so it was not read; copy it by hand if the new machine needs it
+- swarm/lead/manual/x.cfg: not a record handover copies, so it was not read; copy it by hand if the new machine needs it
+- swarm/lead/resume/x.cfg: not a record handover copies, so it was not read; copy it by hand if the new machine needs it
+- swarm/optimise/x.cfg: not a record handover copies, so it was not read; copy it by hand if the new machine needs it
```

```diff
 - swarm/panes/review-s1.lock: this machine's lock
+- swarm/panes/x.cfg: not a record handover copies, so it was not read; copy it by hand if the new machine needs it
+- swarm/poll-cache/x.cfg: not a record handover copies, so it was not read; copy it by hand if the new machine needs it
+- swarm/restack/x.cfg: not a record handover copies, so it was not read; copy it by hand if the new machine needs it
+- swarm/reviews/x.cfg: not a record handover copies, so it was not read; copy it by hand if the new machine needs it
+- swarm/reviews/fallback/x.cfg: not a record handover copies, so it was not read; copy it by hand if the new machine needs it
+- swarm/tells/x.cfg: not a record handover copies, so it was not read; copy it by hand if the new machine needs it
+- swarm/versions/x.cfg: not a record handover copies, so it was not read; copy it by hand if the new machine needs it
+- memory/settings.json: not a record handover copies, so it was not read; copy it by hand if the new machine needs it
```

## usage stdout

```diff
-#   swarm.sh handover <dir> [--memory <dir>]             write into <dir> (new or empty, outside the repo) what another machine needs that git does not carry: swarm/ (.swarm/ without session logs, agent session ids, this machine's pane and workspace records, launch wrappers, locks, pid files and auto-mode-done, or files named like a token, key or secret), board.patch (the main checkout's uncommitted board edits), snapshot.md (open PRs and this project's agents) and RESTORE.md (how to restore each into a fresh clone, and what it skipped); the lead's memory folder only with --memory
+#   swarm.sh handover <dir> [--memory <dir>]             write into <dir> (new or empty, outside the repo) what another machine needs that git does not carry: swarm/ (only the records swarm.sh writes in .swarm/, less session logs, agent session ids, this machine's pane and workspace records, launch wrappers, locks, pid files and auto-mode-done, and files named like a token, key or secret), board.patch (the main checkout's uncommitted board edits), snapshot.md (open PRs and this project's agents) and RESTORE.md (how to restore each into a fresh clone, and what it skipped); the lead's memory folder only with --memory
```
