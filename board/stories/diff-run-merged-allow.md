---
kind: code
status: ready
fix: true
depends_on: []
touches: [scripts/diff-run-branches.sh]
---

# diff-run applies no allow entry of a story that has already merged

From the v0.39.0 retro (2026-12-07). In a merge group, diff-run applied the allow entries of touches-section-clash and builder-push-nudge, both already on main, whose hunks no longer apply, and went red (run 47756282177, https://github.com/ashourixyz/swarm-dev/pull/1437). It is not a required check, so the merge went through, but the red run is noise.

Skip an allow entry whose story has left the board, or whose hunks the base already holds.

**Done when:**
- In a merge group, diff-run skips the allow entry of a story that has left the board, and of a story whose hunks the base already holds.
- Each skip prints one line naming the entry and the reason, so a skipped entry is never silent.
- An allow entry of a story still on the board, whose hunks the base does not hold, still applies as it does today.
- Tests cover both skips and the entry that still applies, and each goes red with the fix broken.
