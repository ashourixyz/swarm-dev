---
story: intervene-port
pr: 2289
kind: stage
---

# usage names intervene's causes in the Go

`INTERVENE_CAUSES` is deleted from `bin/swarm.sh`: the causes now live in `internal/intervene/intervene.go` as `Causes`.
So `swarm.sh`'s usage line for `intervene` names that list in place of the bash variable.
The fixture is `usage`.

## usage stdout

```diff
 #   swarm.sh retro [--since <tag>] [--memory <dir>]        the release retro's report, read-only, with no gh call: the tag (default the newest v<x.y.z> tag on origin's default branch, the local origin/HEAD, with no fetch) and its commit's day, the swarm.sh that wrote it (its commit, or its version when not a git checkout), then one section per marker in bin/sections/retro/: findings (the declined out-of-scope and deferred findings since the tag that no story carries), incidents (each lead-hand and user-caught line since the tag in full, and the other incident lines), memories (the lead's swarm-dev memory notes in --memory <dir>, by default Claude Code's memory folder for this project, each with its name and description, then a count of the other notes it skipped), reaped (each reap line in events.tsv since the window's day, a count per target, and that a fallback reviewer killed on its timeout writes none)
 #   swarm.sh handover <dir> [--memory <dir>]             write into <dir> (new or empty, outside the repo) what another machine needs that git does not carry: swarm/ (only the records swarm.sh writes in .swarm/, less session logs, agent session ids, this machine's pane and workspace records, launch wrappers, locks, pid files and auto-mode-done, and files named like a token, key or secret), board.patch (the main checkout's uncommitted board edits), snapshot.md (open PRs and this project's agents) and RESTORE.md (how to restore each into a fresh clone, and what it skipped); the lead's memory folder only with --memory
 #   swarm.sh log-finding [--declined <reason> [--because <why>] | --filed] [--reviewer <who>] [--round <n>] <kind> <pr-url> <text>  log one review finding that was fixed (or, --declined, declined for <reason>: out-of-scope, nit, wrong or deferred, with --because the builder's own reason in one line; or, --filed, a declined out-of-scope or deferred one filed as a story, so next stops offering it), by its kind and the reviewer that raised it: codex, fallback, code-review, ci, conductor, lead, skeptic, critic, split-critic, or escaped for a defect found after its PR merged, and with --round the review round it came from, 0 for a plan or board PR (the outer loop)
-#   swarm.sh intervene <kind> <cause> "<one line>"          log a time a person had to step in, as an incident line: lead-hand (the lead acted by hand where a command should have) or user-caught (the user found a problem first), and why, one of INTERVENE_CAUSES
+#   swarm.sh intervene <kind> <cause> "<one line>"          log a time a person had to step in, as an incident line: lead-hand (the lead acted by hand where a command should have) or user-caught (the user found a problem first), and why, one of intervene.Causes (internal/intervene/intervene.go)
 #   swarm.sh hold <slug> <why>                              log that a conductor held a ready story back this wave, and why (what it clashes with and the shared files, or the other reason), as a hold line with outcome ok (<why>); refused for a story whose PR was closed unmerged, which is the lead's
 #   swarm.sh hold --lead <slug> <why>                       the lead's hold: keep a story on the board out of unblock --startable, story, restart and step-up until hold --release, logged as a hold line with outcome lead (<why>); a close of its builder counts no attempt and starts no step-up, and next and status list it as a lead-hold: line
 #   swarm.sh hold --release <slug>                          lift the lead's hold on a story, logged as a hold line with outcome released; refused for a story under none
```
