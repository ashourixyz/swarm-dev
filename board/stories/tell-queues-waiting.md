---
kind: code
status: ready
epic: tells-kept
depends_on: []
touches: [internal/tell/tell.go:byState, internal/tell/tell.go:waiting, internal/tell/tell.go:enqueue, internal/tell/tell_test.go, internal/tellqueue/queue.go:Queue, internal/tellqueue/queue_test.go, "cmd/swarm/tell.go:enqueue", cmd/swarm/moved_tell_test.go, docs/reference-building.md:the tell queue]
estimate_lines: 230
easy: false
---

# A tell to an agent that waits on a question, or gives no state, is queued

`swarm.sh tell` queues a findings, nudge or resume tell for a busy agent and refuses one for an agent that is waiting on a prompt or whose session gives no state (internal/tell/tell.go:byState and waiting). A refused tell is kept nowhere, so a sender that does not retry loses it, and one that does retries for nothing.

- `waiting*` and `herdr:blocked` over a pane that is not clear, `unknown` and `herdr:unknown` go to the queue the busy arm uses, through the same `enqueue`. Over a clear pane a waiting agent is still told at once. `gone` and any other status still refuse.
- The line says why it is queued: `queued: <agent> (waiting on <what>); ...` or `queued: <agent> (no state); ...`. For a waiting agent it still names the pane read and the answer that lets the tell through, as the refusal does now. The busy line stays word for word, since briefs and tests quote it.
- A queued tell's own delivery that meets one of these states goes back in the queue, as one that meets a busy agent does.
- The lead is told of a tell stuck this way by `stuck-tell-to-lead`. The two share no code and may land in either order.
- Every other refusing branch of Tell keeps the text with its sender and says why. Cover in one table each that internal/tell/tell_test.go lacks: a `Deliver` that dies, and a queue error from `enqueue`. Notes are `gone-note-to-lead`'s.
- Update the tell queue section of docs/reference-building.md, and any doc that says such a tell is refused, in the same PR.

**Done when:**

- A table test over the four states gives a queued entry, exit 0 and a line that names the state. Put back either refusal and it goes red.
- A replay test sends one agent 109 nudges through Tell and a real queue, 34 of them waiting on a question and 75 with no state, in mixed order, and finds one queued entry, holding the last nudge's text. Use made-up names and text. Refuse one of the two states and it goes red.
- A queued tell whose delivery meets a waiting agent is still queued after it, for the same pane, with its text unchanged.
- A queued tell for a pane the agent has left is not sent to its new pane, in each of the two new states.
- Each refusing branch of findings, nudge and resume in Tell has a test that names where the text is afterwards.
