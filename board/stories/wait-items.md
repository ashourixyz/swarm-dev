---
kind: code
status: ready
epic: waits-list
depends_on: []
touches: [internal/next/waititem.go, internal/next/waititem_test.go, "internal/next/waiting.go:WaitingOnUser and waitRun", internal/graph/holdsup.go, internal/graph/holdsup_test.go]
estimate_lines: 300
easy: false
---

# What waits on the user is read as items, each with its link and what it holds up

Today next.WaitingOnUser gives text rows alone (internal/next/waiting.go:93). The list, its command and the sibling epics need the parts.

- New internal/next/waititem.go: WaitItem holds Kind, Slug, File (its board file), URLs, Branch, Why, Row, HoldsUp and Decision. WaitDeps.WaitItems(holds, given) holds the rules WaitingOnUser has now, and WaitingOnUser returns each item's Row. One set of rules, no second copy.
- WaitingOnUser keeps its signature, rows, order and errors: internal/prqueue/review.go:124 parses the rows, and cmd/swarm/lead_heads.go:174, lead_lines.go:79, next.go:951 and next_forms.go:272 call it. None of them changes.
- A PR row's tags and URLs come from MergeRows' text, read with the constants in internal/next/mergerows.go. The text does not change.
- Branch is board/plan-<hld>, board/finish-<hld> or board/stage-v<x-y-z> for the three rows that name no PR.
- graph.HoldsUp(file): the open stories and epics whose depends_on names the item, and for an epic its own open stories too. Direct ones only.
- Decision is true for a ready story no agent builds, a draft epic or HLD that is the user's, a later epic and an HLD that cannot be planned. It is false for a staged epic, a draft the lead sets active, and blocked or later stories.
- Nothing a user sees changes.

**Done when:**

- internal/next/waiting_test.go and its recorded rows pass unedited. Change one row's text and TestWaitingOnUser goes red.
- A table test over a board with one item of every kind checks Kind, Slug, File, URLs, Branch and Decision. Leave one kind unset, or mark a staged epic a decision, and it goes red.
- A test: a story with a protected-path PR, a review-required PR and a plain one gives three items, each with only its own URL and tag. Give each item all the URLs and it goes red.
- A HoldsUp test: an item two open stories and one epic depend on names those three, a finished dependent is left out, and an item nothing depends on gives none. Count the finished one and it goes red.
