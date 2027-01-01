---
status: active
parent: sqlite-store
depends_on: [prompt-rows]
---

# The user judges the work record after a week

The stop at the end of goal 2 of `sqlite-store`. Messages move only on the user's yes here.

**Done when:**

1. The record has run on this board for seven days, and 20 requests and 20 merged stories have gone through it, whichever comes later.
2. One `kind: lead` story with a **You:** step gives the user five things:
   - the prompts, the requests, the "answered" and "none" lines by kind, the rows left unanswered and the prompts that got no row, beside the problem's counts of about 50 status questions and 15 stall questions in six days;
   - the work raised, and how many of those the user says were false;
   - the times a request outlived a `/clear`, a restart or a new lead;
   - the time `swarm.sh work` takes to print;
   - a sample of what it prints, given in chat and never in the public repo.
3. On a yes, `notes-in-store` and `tells-in-store` are set active, and their `depends_on` keeps the order. On a no, `notes-in-store` and `tells-in-store` are dropped and the record stays, unless the user asks for a revert, which is a story of its own.

Out of scope: any code.

**Constraints:** the parent's Constraints and Non-goals hold here.

**Areas:** none.

**Your part:** say whether messages move too, and which of the work raised was raised for nothing.
