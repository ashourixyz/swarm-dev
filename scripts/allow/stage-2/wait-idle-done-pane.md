---
story: wait-idle-done-pane
pr: 1726
kind: stage
---

# usage says what wait --idle does on a conductor

The story makes `wait --idle` on a conductor return idle or done, report or not, once its turn is over with no background task live, so the `wait` line of swarm.sh's usage says so.

## usage stdout

```diff
-#   swarm.sh wait [--stall] [--idle] [--past <sha>] <name> [timeout-ms]  block until the agent settles (a review agent: until its findings file exists too); exit 1 at the timeout; exit 4 with "stuck: api error" (an API-error stop wait's resumes did not clear), "stuck: model error (<line>)" (a 400 or 404 that names the model, never resumed) or "stuck: no output for <N>m (<pane>)"; on the usage limit it picks "continue automatically" and waits on; --stall: also exit 3 when a builder stalls; --idle, on a builder's wait (not a conductor's or a review agent's): exit 5 when it ends on anything but idle or done (auth, waiting, gone, stepped up:, stepping up:); --past <sha>, on a builder (<name> its story's slug): also exit 0 with "pushed <new sha>" on the first poll its story worktree is clean at another commit that is the PR's head (gh is asked only once the worktree has moved); a short <sha>, a conductor, a review agent, --until-report, --lead or a name with no story or worktree is refused
+#   swarm.sh wait [--stall] [--idle] [--past <sha>] <name> [timeout-ms]  block until the agent settles (a review agent: until its findings file exists too); exit 1 at the timeout; exit 4 with "stuck: api error" (an API-error stop wait's resumes did not clear), "stuck: model error (<line>)" (a 400 or 404 that names the model, never resumed) or "stuck: no output for <N>m (<pane>)"; on the usage limit it picks "continue automatically" and waits on; --stall: also exit 3 when a builder stalls; --idle, on a builder's wait (not a conductor's or a review agent's): exit 5 when it ends on anything but idle or done (auth, waiting, gone, stepped up:, stepping up:); --idle on a conductor: also return idle or done, report or not, once its turn is over with no background task live; --past <sha>, on a builder (<name> its story's slug): also exit 0 with "pushed <new sha>" on the first poll its story worktree is clean at another commit that is the PR's head (gh is asked only once the worktree has moved); a short <sha>, a conductor, a review agent, --until-report, --lead or a name with no story or worktree is refused
```
