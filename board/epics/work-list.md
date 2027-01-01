---
status: active
parent: sqlite-store
depends_on: []
---

# One command says where every piece of work stands

The list in goal 2 of `sqlite-store`, for the work the board already holds. It reads `.swarm/events.tsv`, git and GitHub, needs no store, and so starts at once. `work-requests` adds the requests to it.

**Done when:**

1. `swarm.sh work` lists each story and epic on the board that is not done, with its owner now, its last movement and how long ago, and what it waits on, longest quiet first. It never prints 0 or nothing for what it could not read; it says so.
2. Each piece of work has one owner at a time: the user, the lead, a conductor, a builder or a review agent. This epic names the owner for each state a story can be in, the merge queue and the gap between a builder and its review agent among them, and a test walks a story through each state and finds an owner in every one.
3. The last movement is read when someone asks. No command writes it anywhere.
4. The events that count are listed by name in the docs: a commit or a push on its branch, a PR opened or changed, a review, a check's result, a merge, and a board commit that changes its file. A builder's tool activity counts for the story it builds, as the stall rule reads it today. The lead's activity moves nothing.
5. Nothing an agent writes counts: a tell, a note, a report or a line in chat. A test runs every `swarm.sh` command an agent may run, and finds the age unchanged for each one not on the list.
6. Work held by an agent on an older version still shows, through the events it leaves.
7. `swarm.sh status` and `swarm.sh waits` stay as they are, and the docs say what `work` adds.

Out of scope: requests, raising quiet work, and any copy of a story's status.

**Constraints:** the parent's Constraints and Non-goals hold here.

**Areas:** internal/work/owner.go, internal/work/moved.go, internal/work/list.go, cmd/swarm/work.go, bin/readonly/work, cmd/swarm/usage.txt:work, docs/running.md:where everything stands, docs/reference-lead.md:swarm.sh work

**Your part:** none.
