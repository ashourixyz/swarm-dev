---
kind: code
status: ready
fix: true
touches: [internal/next/front.go:frontHasReadyStory, internal/next/front_test.go:lead hold, internal/next/ready.go:BoardReady, internal/next/conduct_test.go:lead hold, cmd/swarm/next.go:BoardReady wiring, internal/touchesrows/idle.go:ready with no build, internal/touchesrows/testdata/idle/cases.json:lead hold ready]
estimate_lines: 180
---

# Leave lead-held stories out of next's conductor starts and its ready-with-no-build lines

Fixes https://github.com/ashourixyz/swarm-dev/issues/2100. All the code is Go.

With every ready story of three epics under `swarm.sh hold --lead`, `next` still printed `conduct <epic>` front lines and started their conductors, twice in an hour. Each found nothing to build and sat idle on a machine out of memory. It also printed `idle: <slug> is ready with no build, exit: swarm.sh story --strict <slug>` for six held stories.

The lead holds come from `hold.Leads(events)` (internal/hold/hold.go:54), as `leadHolds` (internal/next/holds.go:602) and unblock (internal/unblock/unblock.go:254-263) already read them.

1. `frontHasReadyStory` (internal/next/front.go:271-293) skips a lead-held story. `FrontBoard` (:54-60) carries parsed event rows only, so give it the held set.
2. `BoardReady` (internal/next/ready.go:104, `buildable` at :264, wired at cmd/swarm/next.go:901) drops lead-held stories, so `ConductReady` (internal/next/conduct.go:440) starts no conductor for an epic whose ready stories are all held.
3. The `ready with no build` filter at internal/touchesrows/idle.go:478 skips `r.held[slug]`, as :208 and :378 already do.

**Done when:**
- A front_test.go case: an epic whose only ready story is lead-held gets no `conduct <epic>` line; released, it gets one. Falsified by removing the skip: red.
- A conduct_test.go case: next starts no conductor for that epic.
- A cases.json case: a lead-held ready story gets no `idle: ... is ready with no build` line, and an unheld one still does.
- docs/reference-lead.md's `lead-hold:` item says the story gets no conduct or ready line, in its own sentence.
