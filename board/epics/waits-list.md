---
status: active
parent: nothing-waits-unnoticed
depends_on: [misses-measured]
---

# One list holds everything that waits on the user

One goal of `nothing-waits-unnoticed`, whose Problem section gives the evidence.

**Done when:**

1. `swarm.sh status`'s Waiting on you section holds every merge, approval, decision and login that waits on the user, each with its link and age, and one command prints that section alone.
2. The list is worked out from the board and GitHub on each run, as it is today, so an item leaves it once GitHub or the board shows it done.
3. A PR is on the list as ready to merge only when the check behind `swarm.sh ready` says so. Otherwise the list gives that check's reasons.
4. The epic states how many GitHub reads an hour the list costs with 10 PRs in review, and a test holds that number.
5. The same command lists every project on this machine.
   It knows them from one file in the user's config folder, which `swarm.sh lead` adds a project to, and it names a project whose folder has gone.
6. Before leaving, the user can print every open decision in one go, each with what it holds up.
   The list is for reading: the lead still asks one question at a time.
7. Given a time, the command sums up what has merged, which stories were held or escalated, and what has come to wait on the user since then.

Out of scope: notifications, the outside check, a new ready command, and any file but the list of projects.

**Constraints:** the parent's Constraints and Non-goals hold here.

**Areas:** internal/status/report.go:waiting, cmd/swarm/status.go:the waiting-only form, internal/review/ready.go:ReadyAnswer's callers, internal/leadsession:the list of projects, docs/running.md:Waiting on you, docs/reference-building.md:status

**Your part:** none.
