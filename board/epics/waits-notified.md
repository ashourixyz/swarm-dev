---
status: active
parent: nothing-waits-unnoticed
depends_on: [waits-list]
---

# A new item on the list reaches the user as a desktop notification

One goal of `nothing-waits-unnoticed`, whose Problem section gives the evidence.

**Done when:**

1. It is a Mac notification, and `notify-send` on Linux.
2. While the lead's watcher (`swarm.sh wait --lead`) runs, the watcher sends it. `outside-check` sends what the watcher cannot.
3. An item that stops a build, a merge or a story's start until the user acts notifies within a minute of the watcher finding it.
   A PR notifies once the ready check passes, or as not checked when that check could not run. One that is not ready is asked about again every 5 minutes: at most 360 GraphQL calls an hour with 10 such PRs, and none when nothing is new.
4. The rest are grouped into one notification, at most once in an interval the user can set, 30 minutes by default.
5. During quiet hours the user sets, nothing notifies. The first sender to run after they end sends one notification that names what waits.
6. An item notifies once. What was notified, and when, is kept in one small file in `.swarm/`.
   Once is for each wait: a PR held again at a new head is a new one. A sender killed between the notification and its record sends that one again, since the other order could lose it.
7. `swarm.sh doctor` posts a test notification and records the user's yes. Until then it prints `not confirmed`.
8. On a machine that cannot show a notification (over SSH, with no desktop, or with no `notify-send`), `doctor` says that the user gets only the list.
9. A test for the miss this epic fixes: with several reviewed PRs held for the user and the lead's session busy, the watcher notifies once, naming how many wait.

Out of scope: the outside check, Slack, email, and installing anything to show a notification.

**Constraints:** the parent's Constraints and Non-goals hold here. The one new interface and adapter are named for both uses, the notification and the scheduler job that `outside-check` adds to them.

**Areas:** internal/iface/desktop.go:the one new interface, internal/adapter/desktop:its adapter, internal/layers/doc.go:the adapters, internal/layers/classes_test.go:adapterOf and TestAdapterTableMatchesTree, internal/leadwait/poll.go:the notification, internal/doctor/doctor.go:the test notification, bin/settings:the interval and the quiet hours, internal/handover/copy.go:the files left behind, AGENTS.md:the layer rules

**Your part:** confirm `doctor`'s test notification, and set quiet hours or say you want none.
