---
kind: code
status: ready
fix: true
loop: true
depends_on: []
touches: [internal/brief/conduct_stop.go, internal/brief/testdata/conduct, internal/brief/testdata/conduct_stop/review.txt, internal/brief/conduct_stop_test.go, tests/epic_layout_test.sh:report for the lead, docs/reference-lead.md:to-lead note]
estimate_lines: 50
easy: true
---

# A conductor's refused tell reaches the lead at once

Needs nothing. Fixes https://github.com/ashourixyz/swarm-dev/issues/2032. The PR body has `Fixes #2032`, so the merge closes it.

Of the four asks left in the issue's last comment, `wait --lead` already shows a second stop (`stopped:`), a story held for the lead (`held:`, `escalated:`) and a failed step-up (`step-up failed:`) without the conductor. A refused tell has no line of its own: the conductor's brief sends it only to its report. Change that sentence so a refused tell also goes in a to-lead note, as #2911 did for a refused merge. `ToLeadLines` prints the note already, so no Go logic changes.

**Done when:**
- The conductor's brief says it in every variant, and the test beside `TestConductStopMergeNote` fails without it.
- The PR body names the line that covers each of the other three asks and the test that pins it.
