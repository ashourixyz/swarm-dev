---
kind: code
status: blocked
epic: waits-list
depends_on: [waits-command]
needs: waits-command (cmd/swarm/waits.go, the row function and how a flag registers its form)
touches: [cmd/swarm/waits_decisions.go, cmd/swarm/waits_test.go:decisions, "cmd/swarm/usage.txt:swarm.sh waits", "docs/reference-building.md:swarm.sh waits"]
estimate_lines: 200
easy: false
---

# swarm.sh waits --decisions prints the open decisions, each with what it holds up

Needs from waits-command: cmd/swarm/waits.go, its row function and the way a flag registers its form.

The code is written. waits-command split it off for size, and it is the draft PR 3367 on the branch `story/waits-command-decisions`, which no story lists. Merge that branch into yours (`git fetch origin story/waits-command-decisions`, then `git merge origin/story/waits-command-decisions`), bring it up to date with main, check it against the lines below and open your PR. Name PR 3367 in your PR body, then close it with no comment.

- `--decisions` prints the decisions and questions alone, oldest first, each with `holds up: <slugs>` or `holds up nothing on the board`.
- It is for reading: no prompt or brief tells the lead to ask from it.
- It is its own file and registers its form from an init. It is read-only, as `swarm.sh waits` is.

**Done when:**

- A test: `--decisions` lists a lead story with the two stories it holds up and a draft epic that holds up nothing, in age order, and no PR. Drop the order or the held-up stories and it goes red.
- The usage line and docs/reference-building.md name the flag.
