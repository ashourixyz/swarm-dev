---
kind: lead
status: blocked
epic: after-ports-lead-items
depends_on: [conductor-merge-note]
needs: "conductor-merge-note: its merged PR URL, which both comments name"
touches: ["board/stories/lead-items-issues.md"]
estimate_lines: 0
easy: true
---

# Lead: tell issues 2032 and 2033 what shipped

Needs conductor-merge-note: its merged PR, the change these issues are told about. Needs stage3-exit, as every story here.
This is the epic's Your part step. No builder runs it.

1. Lead: once conductor-merge-note's PR has merged, comment on https://github.com/ashourixyz/swarm-dev/issues/2032 with that PR's URL:
   - A conductor now writes a refused merge (run-merge-again, unconfirmed, a base red or timed out after it) to the lead as a to-lead note, which wait --lead prints as a `note:` line on its next poll.
   - Review agents' refusals already print `stopped:` and `merge:` lines (refused-merge-line, #2179).
   - Four of the issue's asks stay open, since the epic covered only a refused merge: a second stop of a story, a story held for the lead, a refused tell and a failed step-up still go to the conductor's report only (internal/brief/conduct_stop.go).
2. **You:** say whether 2032 closes with those four left, or stays open for them. The lead closes it only on your yes, quoted here.
3. Lead: issue https://github.com/ashourixyz/swarm-dev/issues/2033 is closed already (to-lead-notes, #2130), so it gets a comment and stays closed. The comment names the same PR URL and says the conductor's brief now uses that note for a refused merge.
4. Lead: read each comment back with `gh api`, and record here both comment URLs, their dates and the PR URL each names.

**Done when:**
- Issues 2032 and 2033 each have a comment dated after conductor-merge-note's merge that names that PR's URL, the one on its story's `prs:` line or its `merge` line in events.tsv.
- 2032's comment names the four asks that stay open: a second stop, a lead hold, a refused tell and a failed step-up.
- This file records both comment URLs, read back with `gh api`.
- 2032 is closed only with the user's yes quoted here; 2033 stays closed.

**Done (2026-12-27, the lead):** conductor-merge-note merged as https://github.com/ashourixyz/swarm-dev/pull/2911 (2026-12-26T14:35:42Z).
- The user's answer on step 2 (2026-12-26): "Post both, keep #2032 open". #2032 stays open for the four asks still unshipped.
- #2032's comment, read back with `gh api`: https://github.com/ashourixyz/swarm-dev/issues/2032#issuecomment-8107833620, created 2026-12-27T00:46:36Z. It names #2911 and the four open asks: a second stop, a lead hold, a refused tell and a failed step-up.
- #2033's comment, read back with `gh api`: https://github.com/ashourixyz/swarm-dev/issues/2033#issuecomment-8107833998, created 2026-12-27T00:46:37Z. It names #2911, and the issue stays closed.
