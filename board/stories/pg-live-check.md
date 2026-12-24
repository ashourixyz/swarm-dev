---
kind: lead
status: blocked
epic: port-guard
risk: high
port: true
depends_on: [pg-switch, readers-exit, port-merge, port-upgrade]
needs: pg-switch: its merge to main, which the patch carries.; the epics this one waits on (readers-exit, port-merge, port-upgrade): this epic is planned ahead of them, so every story waits until they land
touches: []
estimate_lines: 0
easy: false
---

# Lead: ship the switch to the prerelease ref and check in a live session that a raw merge and a git reset --hard are still refused

Needs pg-switch merged. No builder runs it. It is the epic's own last step (its Your part), and port-hooks starts only once it is done. 1. Lead: before the patch, check that stable and prerelease point at their expected tags (L2: `git ls-remote origin stable prerelease`). 2. Lead: once main's CI on the switch's merge is green and `swarm.sh next` prints release, dispatch diff-run.yml with `from` set to the tag prerelease is on and speed.yml with `base` set to that tag, once each, and read both; then cut the patch through /swarm-dev:swarm's release arm (`swarm.sh merge --release`). 3. Lead: after the patch, check both refs again (L2), update the plugin, and run `swarm.sh version` once before other work. 4. Lead: restart the sessions. In a live session, in a throwaway swarm project (a git repo under /tmp, with `swarm.sh init` run there and one tracked file changed), run `gh pr merge 0` and `git reset --hard`. Both must be refused: `merge-guard: blocked (gh pr merge).` and `merge-guard: blocked (git reset --hard would drop work in the main checkout).`. If the guard failed, the merge names no PR and the reset drops only the scratch change. 5. Lead: if the swarm stalls on the Go guard (a call refused that it should pass, or a hang), revert or fix the port on main, move prerelease back and restart the sessions (L2; HLD:433-436), and log it with `swarm.sh intervene`. The lead quotes the refs, the two refusal lines and any rollback in the PR that finishes this story.

Re-read (2026-12-24, reread-port-guard, main 07122aafa): main is on v0.48.9, so the patch is the next v0.48.x (or whatever minor main is on then), not a v0.32.x. Since the plan, the lead's rules (AGENTS.md:111-112, #2203) put a checkpoint before each port patch's bump: diff-run.yml from prerelease's tag and speed.yml against it, once each, read; and after the patch the lead watches the first merges on prerelease before it cuts the next. The patch gate passes pg-switch, a port: true story, only when every tests/ file its PR changes is in its touches (AGENTS.md, the lead's patch rule).

**Done when:**
- (1) The two refusal lines from the live session are quoted, with that session's `swarm.sh version` line. (2) git ls-remote shows stable and prerelease on their expected tags before and after the patch, quoted. (3) Either no stall, or the rollback's ref move and restart are recorded.
- The PR that finishes this story links the diff-run.yml and speed.yml runs dispatched before the bump, each read, and names the first merges on prerelease the lead watched after it.
