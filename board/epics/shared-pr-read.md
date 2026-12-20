---
status: active
hld: 2026-12-13-swarm-dev-v0-48-port-by-velocity-operator-merges
depends_on: [port-wait-pr]
---

# One shared read of a repo's open PRs for all watchers on a machine

## Goal

HLD goal 18. All watchers of a repo on one machine share one read of its open PRs, at most once a `watch_poll`. It runs on the Go that port-wait-pr leaves, since watch's read is bash today.

## Done when

**Done when:**
- Watches of one repo, started from two boards on one machine under one gh login, make at most one read of its open PRs per `watch_poll` between them. The gh stub's log shows it on the GraphQL path and on the REST fallback.
- Two logins, or two hosts, share nothing.
- The PR lists each read of a PR's head that `wait-pr` and `wait` still make themselves, and why. (Restated 2026-12-20 by decide-done-when-3: wait-pr's head comes inside its own GraphQL checks query, and dropping it would cost more than it saves.)
- With a pinned clock, a copy older than one `watch_poll` is read again.
- tests/watch_cache_test.sh's claims hold on the GraphQL path, with its flakes fix kept (ON=0.2 and the rename, https://github.com/ashourixyz/swarm-dev/pull/1119).

## Out of scope

- `gh_api` (after-ports).
- A merged or closed state for tidy: the copy holds open story/* PRs only.
- A bash change to share the read before the port.

## Constraints

- watch's open-PR read is a bash `gh api graphql` that goes through no cache (bin/lib/merge.sh:3447, :4549). The poll cache wraps only the REST fallback (watch_gh, :4762-4765) and ci_gate, and bash picks its folder under the project (:3591, :4421, :4764). Contradiction 11.
- watch-reads-go, watch-loop-go, watch-switch and wait-pr-switch (port-wait-pr) move those reads to Go. This epic's stories run after them.
- A protected package imports only the other three, internal/iface and internal/clock (AGENTS.md:370). So the shared read widens internal/merge/pollcache.go and cannot use internal/ghcache. Its stories are listed under the carve-out.
- The key is the argv and filter today (internal/merge/pollcache.go:53-60). A machine-wide one adds the host and login.
- A machine-wide folder sits outside .swarm/, where no test may write to the real path. A path override is a new SWARM_ name with a row in docs/port/swarm-names.tsv.
- wait-pr reads one PR, not the list (bin/lib/merge.sh:3608). The list is the newest 100 open PRs and fails past one page (:3374-3387).
- merge-deps-context (port-wait-pr) touches pollcache.go and pollcache_lock.go, and needs a re-read against this epic.
- It adds no setting, so its stories can be `fix: true` and ship in the next port patch. It carries no `stage:`. If the plan finds it needs a setting, it waits for v0.49.0.
- The speed job fails more process starts. A cached read is at most one `watch_poll` old. Docs: docs/reference-models.md:299-304.

**Areas:** internal/merge, internal/watch, cmd/swarm, docs/port, docs/reference-models.md, tests

**Your part:**

- You: decide whether goal 18 waits for port-wait-pr, as planned here, or lands in v0.48.0 with a bash change as a named exception to HLD § 2 (contradiction 11).
- You: your go of 2026-12-13 covers the stories that change internal/merge. The plan's board PR lists them.
