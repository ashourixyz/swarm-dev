---
kind: lead
status: ready
epic: lead-wait-fixes
depends_on: []
touches: [board/stories/lead-stop-wakes.md:Screen]
estimate_lines: 0
---

# Lead: get the real screen of an agent turn that ended on a network error, for lead-stop-wakes

lead-stop-wakes needs the real last screen of a turn that ended on a network error, with no `API Error:` line (incident 783, board/retros/v0.31.0.md:396). Its builder must not invent it, so this story holds it until the screen is on its story.

1. **You:** the next time an agent's pane stops on a network error, copy its last 40 lines (`herdr agent read <name> --source recent-unwrapped`) and give them to the lead. Cut anything private.
2. Lead: paste the screen verbatim under lead-stop-wakes' **Screen** paragraph, in a board PR, and merge it.

**Done when:**
- lead-stop-wakes holds the screen verbatim under **Screen**, merged to main.
