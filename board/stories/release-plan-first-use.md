---
kind: lead
status: blocked
epic: ci-scripts-to-go
easy: true
risk: high
depends_on: [release-switch-to-go]
after: ci-scripts-to-go
needs: release-switch-to-go (the user's merge of it is the yes, and puts the Go plan in release.yml)
touches: [board/stories/release-plan-first-use.md]
estimate_lines: 0
---

# Lead: the first real release the Go plan decides

**Scope:**

Needs release-switch-to-go merged by the user. That merge is their yes to a real release under the Go plan. This story checks the first one. `after: ci-scripts-to-go`: it does not hold the epic open, so bash-tools-out need not wait for a release.
1. Lead: write the merge's date and PR here. On the next push with no bump, read release.yml's build job: it prints steps=none and the publish job is skipped. Write down the setup-go and plan steps' times (the plan was 0 to 1 s in bash).
2. Lead: cut the next due release as usual (`swarm.sh merge --release`) and read both jobs' plan lines.
3. **You:** look at that release on GitHub (nine files, its tag on the bump commit, prerelease at that commit) and tell the lead that the port stays, or to revert it.
4. If the plan refuses or is wrong, nothing is published: every write step waits on its output. Running that job again uses the same commit's code, so it fails again. Revert release-switch-to-go's PR; the revert is a push with no bump and publishes nothing, so the next version bump makes the release and the failed version is skipped.

**Done when:**
- This file records the merge that was the yes, and the user's answer to step 3, each with its date.
- The first bump's publish job printed `steps=draft attach publish move`; the release has its nine files uploaded, its tag is on the bump commit and prerelease is at that commit.
- A push with no bump printed steps=none, and its two step times are written here. Over 60 s together goes back to the lead as a story.

**Record:**
- Step 1, 2026-12-30: the user merged https://github.com/ashourixyz/swarm-dev/pull/3274 at 23:33 UTC (82dfe5909), which is their yes. The next push with no bump, 020c6977f (run 52863346923), printed steps=none and the publish job was skipped. setup-go took 7 s and the plan 6 s.
- Step 2, 2026-12-31: v0.52.0 (57bd6e37b, run 52882302424) was published at 01:58 UTC. Both jobs' plans printed steps=draft attach publish move. It has its nine files, and its tag and prerelease are at the bump commit.
- Step 3, 2026-12-31: asked whether to keep the Go release script for good, the user said yes. The port stays. v0.52.1 (dfd8724a7, run 52892765925) had gone out by the same plan at 03:20 UTC with its nine files.
