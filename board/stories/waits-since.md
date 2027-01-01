---
kind: code
status: blocked
epic: waits-list
depends_on: [waits-command]
needs: waits-command (the rows with their times, and the form registry)
touches: [internal/next/waitsince.go, internal/next/waitsince_test.go, cmd/swarm/waits_since.go, cmd/swarm/waits_since_test.go, "cmd/swarm/usage.txt:waits --since", "docs/reference-building.md:waits --since"]
estimate_lines: 270
easy: false
---

# swarm.sh waits --since <time> sums up what happened while the user was away

Needs from waits-command: the rows, each with the time it began to wait, and the form registry.

- `<time>` is a duration back from now (`8h`, `90m`), a day (`2027-01-01`) or a local minute (`2027-01-01T18:00`). Anything else, and a time in the future, exits 2 with the usage.
- Three parts, from .swarm/events.tsv and the board, with no gh read of its own. internal/next/waitsince.go holds the rules.
- Merged: each `merge` line with outcome ok, and each `reconcile` line `ok (finished by its PR)`, which is how a merge the user made shows. One line an item, with its PR URL when a `review` line names it. Any other merge outcome is no merge.
- Held or escalated: each story under a lead hold (`hold` with outcome lead), with its why or that it was released. A conductor's `ok` hold is only its pacing: give the count, and never read one as lifting a lead hold. Each `escalate` line, as a step up to a stronger model. Each successful `escalated` line (internal/leadblock/escalate.go), as handed to the lead, also when the story has since been reset or has left the board. Keep the last two apart in words.
- Came to wait: the rows whose wait began at or after the time, with `ready: not checked` on a PR, since this form asks GitHub nothing; the line under them names `swarm.sh waits`. Rows with an unknown age are counted in a line of their own, so none is hidden.
- An empty part says `none since <time>`. When the log starts after the time asked for, or cannot be read, say so in place of `none`.
- Docs: usage.txt and docs/reference-building.md.

**Done when:**

- A table test over an events file: an ok merge, a merge the user made, a refused merge, a held merge, a lead hold, one released since, a lead hold followed by a conductor's `ok`, a step up, an escalation to the lead, one whose story was then reset, a failed one, and the same kinds before the time. Count the refused merge, or read only `merge` lines, and it goes red.
- A story with both a `merge` and a `reconcile` line is listed once.
- A test: of three waiting rows, one newer than the time, one older and one of unknown age, the first is listed, the second is not, and the third is in the count.
- A test: a log that starts after the time asked for says so and never prints a bare `none`.
- A table test of the time forms in a fixed local zone, and exit 2 for `yesterday`, an empty value and a future time. Read the day as UTC and it goes red.
