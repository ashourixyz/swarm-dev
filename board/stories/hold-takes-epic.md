---
kind: code
status: ready
fix: true
loop: true
touches: ["cmd/swarm/hold.go:holdLeadForm", "cmd/swarm/hold_test.go", "internal/next/ready.go:PlannableEpics", "internal/next/ready_test.go", "internal/next/gate.go:held story", "docs/reference-lead.md:swarm.sh hold --lead", "docs/reference-logs.md:hold", "commands/swarm.md:a lead-hold line", "cmd/swarm/usage.txt:swarm.sh hold --lead", "AGENTS.md:swarm.sh hold --lead"]
estimate_lines: 140
---

# swarm.sh hold --lead takes an active epic that waits on the user before its plan

An active epic with no stories gives the step `plan-epic <epic>`, also while its plan waits on an answer from the user. No command says so to `next`, and `swarm.sh hold --lead` refuses it: `is not a story on the board` (cmd/swarm/hold.go:108).
So the Stop hook ends the lead's turn with `next says: plan-epic <epic>. Start it now, or tell the user why it cannot start.` On 2027-01-02 it did that 16 times in three hours for one epic whose question was still open, and each time cost a turn that told the user the same thing.

`swarm.sh hold --lead <slug> <why>` also takes an active epic that has no story on the board. It logs the same hold line, with the same outcome, and `hold --release <slug>` lifts it.
While an epic is held so, `next` gives neither the `plan-epic` step nor the `idle: epic <epic> has no plan running` line for it, and goes on to the next epic that can be planned, or to the next step.
`next` and `status` print its `lead-hold:` line with the why, as for a story. For an epic the words say that no plan starts, not that no conductor does.
An epic with a story on the board is refused, with the reason: hold its stories instead. So are an epic that is not active and a slug with no file. A slug that a story has too is the story's, as today.
When held epics are all that is left, the step is `gate` with a row for each, as for held stories, and never `done`.
It starts nothing, writes no front matter and adds no new command.
Look at every caller of the plannable epics first, and make the change where they all pass.

**Done when:**

1. With one active epic that has no story, `next` gives `plan-epic <epic>`. After `hold --lead <epic> <why>` it gives neither that step nor the idle line, and prints a `lead-hold:` line with the epic and the why. After `hold --release` the step is back. Leave the hold out of the read and it goes red.
2. With two such epics and the first held, the step is `plan-epic` for the second.
3. With the epic held, the Stop hook lets the lead end its turn when nothing else is left to start. With no hold it blocks, as today.
4. An epic with a story, one that is not active and a slug with no file are each refused, and nothing is logged. With a slug that a story and an epic share, the story is held.
5. With only the held epic left, the step is `gate` and names it, and is not `done`.
6. A hold on a story does what it did: its tests pass unchanged.
