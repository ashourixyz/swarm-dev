---
status: active
parent: sqlite-store
depends_on: [prompt-hook-day, work-requests]
---

# Every prompt the user types to the lead gets an answer

The rows for prompts in goal 2 of `sqlite-store`. Its rule comes from `prompt-hook-day`. If that day shows that typing cannot be told from the rest, this epic is rewritten as that epic says, and the user is told.

**Done when:**

1. Every prompt the user types to the lead gets a row as it arrives, with its id and time and never its text, and only in the session the lead file names. A prompt typed into an agent's pane gets none.
2. The lead answers each row in one of three ways: a request, "answered" for a question closed in that turn, or "none". The last two keep one line and a kind, such as a status question or a stall question.
3. The lead's Stop hook blocks the first stop of a turn that has an unanswered row, and allows the second. A test gives it both.
   `lead_stop = off` does not switch this off, and the lines in `AGENTS.md` and `docs/` about that setting change in the same PR.
   It never blocks over a row that cannot be answered: a store this binary may not write, a session the lead file does not name, or a superseded lead.
4. A row left unanswered is named by `swarm.sh next`, by its id and age, before any other step, in this session or the next lead's. Past 30 minutes it is raised to the user.
5. A request with nothing to point to is closed by naming the row of the prompt in which the user said so. A test refuses a close that names no row, and one that names a row older than the request.
6. A hook that cannot write a row lets the prompt through and appends a line to `.swarm/events.tsv`. `swarm.sh flow` prints, for its window, the prompts, the requests, the "answered" and "none" lines by kind, the rows left unanswered and the prompts that got no row.
7. `swarm.sh work` prints the "answered" and "none" lines for a day the user names.
8. `doctor` prints a line when the lead's Stop hook has given no verdict for a day.

Out of scope: storing what the user typed.

`swarm.sh handover` copies the store whole, while it takes ids out of the other files. This epic stores each prompt's id, so it says whether those may travel.

**Constraints:** the parent's Constraints and Non-goals hold here.

**Areas:** internal/requests/rows.go, internal/adapter/sqlite/rows.go, cmd/swarm/user_caught.go:the prompt's row, cmd/swarm/lead_stop.go:the unanswered row, cmd/swarm/work_request.go:the close, internal/next/front.go:unanswered rows, internal/work/quiet.go:unanswered rows, bin/sections/flow/prompts, internal/sections/flow_prompts.go, internal/doctor/doctor.go:the stop hook line, cmd/swarm/work.go:the day's lines, bin/settings/270-lead_stop:row, AGENTS.md:lead_stop, README.md:lead_stop, docs/reference-models.md:lead_stop, docs/reference-lead.md:lead_stop = off, docs/reference-lead.md:answering a prompt

**Your part:** none.
