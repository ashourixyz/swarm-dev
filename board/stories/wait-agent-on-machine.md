---
kind: lead
status: ready
depends_on: []
touches: [board/hld/2026-12-13-swarm-dev-v0-48-port-by-velocity-operator-merges.md:User decisions]
---

# Lead: run one story from start to merge on the Go `wait`, on the lead's machine

port-wait-agent's Done when ends: "On the lead's machine one story goes from start to merge with it." Every other item held on main once wait-agent-switch (#2725, dcd2423) merged on 2026-12-23. That last item cannot hold before a release: the agents run the installed plugin (v0.48.7), which predates #2725. And no patch could be cut while port-wait-agent, the only epic in port group 1, was on the board. This story carries the item, so the epic leaves the board and the next patch (v0.48.8) can go out.

The lead's steps:
1. Once v0.48.8 (or a later patch) is cut and `swarm.sh upgrade` has moved every agent onto it, check that the installed plugin's `swarm.sh wait` runs the Go binary (the marker in docs/port names `wait`).
2. Watch one story that starts after the upgrade go from `swarm.sh story` to merge, with its conductor's and review agent's `wait` calls on the Go binary.
3. Record the story, its PR and the version in the v0.48 HLD's § User decisions, and `swarm.sh finish wait-agent-on-machine`.

**Done when:**
- A story started after the upgrade to a patch containing #2725 has merged, and the board PR that finishes this story names it, its PR, and the plugin version its agents ran.
