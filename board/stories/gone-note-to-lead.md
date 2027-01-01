---
kind: code
status: ready
epic: tells-kept
depends_on: []
touches: [internal/notes/notes.go:Note, internal/notes/notes_test.go, internal/tell/tell.go:Tell's note branch, internal/tell/tell.go:check, internal/tell/tell.go:find, internal/tell/gone.go:Gone, internal/tell/gone_test.go, cmd/swarm/tell.go:note, cmd/swarm/tell_test.go, internal/conduct/start.go:start, internal/conduct/start_test.go, commands/swarm.md:the restart rule's conductor item, "docs/reference-lead.md:swarm.sh tell <slug> <kind> <file>", docs/reference-lead.md:unread-note]
estimate_lines: 290
easy: false
---

# A note for a conductor that is gone reaches the lead

A note for a conductor that has retired, ended or written its report is refused, and its text stays only with the sender. A note that did land but was never read is deleted when the next conductor starts (internal/conduct/start.go:start removes the old inbox unread).

- Write such a note whole to the channel the lead already watches: a file `.swarm/inbox/to-lead-<conductor>-<unique>.md`, which `wait --lead` prints as its `note:` line (internal/leadagents/tolead.go). One file per note, never one shared file: the lead deletes a file once it has read it, so a note added to it meanwhile would go too. Two notes in the same second get two files. Its first line names the conductor, the sender and why it was not delivered; the note's text follows unchanged.
- From `tell <conductor> note`: a retired name (`conduct-<epic>-done`), no agent of that name, a session that has ended, and a conductor that has written its report. tell still exits 1, and its refusal says that the lead has the text and names the file, so the sender does not send it again. It no longer tells the sender to send the note to the new conductor.
- A herdr list that could not be read, a name another project's agent holds, a missing file and a note to an agent that is no conductor stay as they are: the sender has the text and is told why. So does a hand-off that cannot be written, with the error in the line.
- From a conductor's start: before the old inbox goes, hand over `<conductor>.md` and `<conductor>.reading.md` when they hold text, each as its own file, the second saying the old conductor may have acted on some of it. Remove the old file only once the new one is written. The new conductor is not given the note: the lead decides whether it still applies.
- A start that is refused because a conductor already runs leaves the live inbox alone, as now.
- commands/swarm.md's restart rule has the lead copy those two files aside first. The start now does it, so say that the notes come back as `note:` lines, and drop the copy. Correct the `unread-note:` text and the tell section in docs/reference-lead.md.

**Done when:**

- Two notes sent in the same second to a retired conductor give two files, each with its whole text, and `ToLeadLines` prints both. Use one name for both and it goes red.
- A table test over the four refusals finds the text at the path the refusal names. Drop any one hand-off and it goes red.
- A conductor's start over an inbox with an unread note and a read in progress leaves both texts with the lead and no old inbox file. Remove the hand-off and it goes red.
- With the hand-off's write made to fail, the old inbox file is still there, and a refused note's line says the sender still has it.
- A note to a live conductor still lands in its inbox and makes no file for the lead.
