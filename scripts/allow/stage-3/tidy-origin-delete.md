---
story: tidy-origin-delete
kind: stage
---

# usage names tidy --delete-origin

`swarm.sh tidy --delete-origin` deletes the board and release branches on origin whose PR ended, so swarm.sh's usage gains a line for it after the other `swarm.sh tidy` lines.
The hunk is anchored to the line below, since tidy-stop-lead's own line goes in above it, and the two entries can apply in either order.
The fixture is `usage`.

## usage stdout

```diff
+#   swarm.sh tidy --delete-origin                           typed by the user or the lead, never run by the lead's drive, and with nothing before or after it: delete on origin each board/* and release/v* branch whose PR merged or closed at the branch's tip, with no open PR of its own and none stacked on it, each under a lease on that tip, so one that moved since is kept; print each branch as deleted, or as kept with its reason, then the count; an agent's session, a failed git ls-remote or an origin that pushes to another repo exits 1 with nothing deleted, GitHub's rate limit stops it there, naming how many branches it left unread, and exits 1, and so does a branch whose read or delete failed, once the rest are done; any other run exits 0
 #   swarm.sh unblock [--startable <epic>|--backlog]         mark ready every blocked story whose depends_on are all finished, or, while it has no worktree or story/<slug> branch, finished or stories in its repo with open PRs: it starts stacked on those (with a build already there it prints not stacked:); a child review held (held_by:) only once they all finish, to merge the base in and be reviewed again; --startable: then print startable: <slug> for each ready story of that epic (--backlog: with no epic) whose build has not started, readied now or before, as reconcile last left the board (it never pulls), with (stacked on <parents>) or (its PR <url> was closed unmerged) when that applies; nothing once the epic's file is gone
```
