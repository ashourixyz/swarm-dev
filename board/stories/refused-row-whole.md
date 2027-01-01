---
kind: code
status: ready
depends_on: []
touches: ["cmd/swarm/waits_ready.go:waitsReadySplit", "cmd/swarm/waits_ready_test.go:a refused merge of two PRs"]
estimate_lines: 30
easy: true
---

# waits prints a refused merge's row whole

`waitsReadySplit` (`cmd/swarm/waits_ready.go`) cuts a row's text at the last place its last PR URL stands.
For a refused merge of a story with two PRs, the reason Claude Code gave can quote that URL, so the row loses its words and the start of the reason.

End the cut at the last URL of the run of URLs that follows the item's name.

**Done when:** a test with two PRs, whose reason quotes the second's URL, gets the whole row from `swarm.sh waits`, as `status` prints it. It fails on today's code.
