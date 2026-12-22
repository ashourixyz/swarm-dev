---
kind: lead
status: ready
depends_on: []
touches: [board/hld/2026-12-13-swarm-dev-v0-48-port-by-velocity-operator-merges.md:User decisions]
---

# Lead: cut the first patch with the Go `merge --release` and check it by hand

port-merge's Done when (7): "The lead has cut one real v0.32.x patch with `merge --release` in Go, and checked its files and the ref by hand." Every other item of port-merge held on main when its last story merged on 2026-12-22. This story carries item 7 so that the epic could leave the board, and the epics behind it (port-step-up, port-guard, port-lead-wait) could start, without waiting on a fix to merge first.

v0.48.7 (f3bef620) could not be that patch. `merge --release` refused it over #2637, a one-line change to `.claude/swarm/config` from a `lead/` branch ("not a story or fix-main branch"), so the user merged it by hand. v0.48.7's tag is past #2637, so the next patch goes through the gate.

The lead's steps:
1. Once `swarm.sh next` names the next patch (v0.48.8), dispatch diff-run.yml (from v0.48.7) and speed.yml (base v0.48.7) and read both, as AGENTS.md asks of every port patch.
2. Open the version-bump PR and cut it with `swarm.sh merge --release --upgrade`, which now runs in Go. Do not merge it by hand.
3. Check by hand that the tag is on the merge commit, that the release has all five assets uploaded (`scripts/build.sh --list` names them), that `prerelease` is on the tag's commit, that `stable` has not moved, and that CI on the merge commit is green.
4. Record the patch, its PR and the checks in the v0.48 HLD's § User decisions, along with the user's standing grant of 2026-12-21 to cut port patches with `--upgrade`, and `swarm.sh finish port-merge-go-release`.

**Done when:**
- A patch released through `swarm.sh merge --release` in Go, with no hand merge, and the board PR that finishes this story quotes the five checks of step 3.
