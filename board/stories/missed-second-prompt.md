---
kind: code
status: later
fix: true
loop: true
depends_on: []
touches: [cmd/swarm/note_wake.go, internal/notes/wake.go:Later, docs/reference-review-before-closing.md]
estimate_lines: 100
easy: false
---

# A note's second prompt reaches the conductor even when the pane that sent it closes

docs/reference-review-before-closing.md says a note leaves one check pending, which prompts an idle conductor a minute after the last prompt if its inbox is still there. On 2026-12-29 that prompt never came. The backlog conductor's `finish:` note for load-flaky-tests was written at 05:51:20Z, the conductor's turn ended at about 05:51Z, and it sat idle with the note unread until the lead wrote at 06:59Z.

Not confirmed, and to check first: the note came from the review agent's pane (`reconcile`, w7N:p4), which `close-when-idle` closed at 05:51:34Z, 14 seconds later and before the check was due. The check may have ended with its pane. If that is not the cause, find it before changing anything, and say so in the PR.

**Done when:**
- The PR shows the cause reproduced on the base.
- A test ends the sender's pane or process group before the check is due, and an idle conductor with an unread inbox still gets one prompt. It gets none once it has read the inbox.
- The docs say what the check survives.
