---
kind: lead
status: ready
epic: stage3-order
touches: [board/stories/conduct-stop-rules-go.md:Done when, board/stories/refused-merge-wait-line.md]
---

# Lead: re-check issue 2032 (a passed PR that cannot merge is reported nowhere) on v0.47.2 and name its carriers

Its own story, because lead-loop's issue-2032 story waits on this one alone (board/epics/lead-loop.md:43). reread-port-story and reread-port-merge wait on it by depends_on. Run it after lead-loop's plan board PR has merged, so the carrier it names is on the board. No depends_on can hold that: lead-loop's story waits on this one, so a line back is a cycle, and a slug not yet on the board reads as closed (internal/unblockscan/unblockscan.go:285-306). On v0.47.2, check two things. Is a refused merge of a passed PR still told to the lead only in the conductor's last report? That rule is review_rule's brief text (bin/lib/build.sh:90-161; `goes in your report for the lead` at :155-161). Does the lead's queue still leave out a PR held for the user (internal/prqueue/stops.go:100-126, UserMerges)? Carriers. The Go half is lead-loop's issue-2032 story, with lead-loop.md:21 as its Done when. If lead-loop's plan wrote none, write story refused-merge-wait-line under lead-loop, `status: later`, with that line as its Done when. Never write into lead-loop before it has stories: `next` offers to plan only an epic with none (internal/next/ready.go:122-127). The bash half is conduct-stop-rules-go (port-story), which ports review_rule (board/stories/conduct-stop-rules-go.md:8, :15). Add a Done when line for it, or say in the comment why conductor-lead-note carries it. Post a comment on https://github.com/ashourixyz/swarm-dev/issues/2032 with the finding and each carrier's slug and epic. A conductor's note to the lead is new behaviour: after-ports' line 22, which conductor-lead-note carries (issues-recheck writes it).

**Done when:**
- Issue 2032 has a comment with the v0.47.2 finding, each carrier's slug and epic, and conductor-lead-note for the note.
- The board PR adds a Done when line for the bash half to conduct-stop-rules-go, or the comment says why it needs none; quoted.
- The PR quotes lead-loop's stories on main, with the Go-half story among them: the one lead-loop's plan wrote, or refused-merge-wait-line.
