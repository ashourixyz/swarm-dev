---
kind: code
status: ready
fix: true
depends_on: []
touches: ["internal/oldversion/oldversion.go:Lines", "cmd/swarm/old_version.go:oldVersion", "cmd/swarm/status_arms.go:upgradeLines", "docs/reference-lead.md:old version lines"]
estimate_lines: 120
---

# status stops naming an agent as old once an upgrade has moved it

After `swarm.sh upgrade`, `swarm.sh status` keeps printing `old version: <agent> on <old>, exit: swarm.sh upgrade` for agents the upgrade moved.
On 2027-01-01 the upgrade log said `3 moved, 0 left`, and status still named all three.

`internal/oldversion` takes an agent's version from the last `events.tsv` line written from its pane, so a moved agent reads as old until it runs another command that logs one.
The version it was moved to is already on disk: `internal/upgradeone/told.go`'s `Told` writes it to the versions folder (`c.frame.versionsDir()`), and so does an agent's start (`internal/agentrecord`).
`upgrade_status.go` reads that record already.

A line logged before the record was written no longer makes the agent old. A line logged after it still does, as an agent that runs an older `swarm.sh` is what the check is for.
An agent with no record reads as it does today.
Keep the `_old-version` entry's arguments as they are, since a session on an older version may still run it.

**Done when:**

1. A test moves an agent: old lines from its pane, then a record of the installed version. Status prints no `old version:` line for it. The test fails on today's code, and the PR shows that.
2. A test shows that an older `version=` logged after the record is still named.
3. The `hooks on <v>, swarm.sh on <w>` line and every existing case in `internal/oldversion` still pass unchanged.
4. docs/reference-lead.md says where the version comes from now.
