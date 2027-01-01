---
kind: code
status: ready
fix: true
depends_on: []
touches: ["internal/next/lead.go:frontLeads", "commands/swarm.md:lead <slug> is ready", "docs/reference-lead.md:lead <slug> is ready"]
estimate_lines: 110
---

# next puts the lead story that holds up the most work first

Fixes #3426.

`swarm.sh next` prints its `lead <slug> is ready and holds <epics>` lines in board order.
On a board with 21 of them, the one that held 16 epics looked like the rest and sat for hours while the swarm ran at one or two builders.

Sort the lines by how many stories an agent builds wait on each one, most first, then by how many epics it holds, then in board order.
`leadHolds` already walks every story that waits on the lead story, so count the ones of an agent's kind (`stalls.AgentKinds`) from that walk. Do not write a second walk.
Say the count after the epics: `lead <slug> is ready and holds <epics> (<n> agent stories wait on it), exit: ...`, with `1 agent story waits on it` for one and no brackets for none.
A line with no epic it holds (a `decided:` one) is sorted the same way.

Leave `next`'s step as it is. The heaviest story is then the first of the lead lines, and the count says why.
Check whether anything compares these lines between runs, such as `wait --lead`'s seen file. If so, a changed count alone must not wake the lead again.

**Done when:**

1. A test has three ready lead stories, where the last in board order holds up the most agent stories, and finds it first, with its count. It fails on today's code, and the PR shows that.
2. A test shows that two with the same counts keep board order.
3. A test shows that a waiting `kind: lead` story and a done story are not counted.
4. `commands/swarm.md` and `docs/reference-lead.md` give the new line and its order.
5. The PR body has `Fixes #3426`.
