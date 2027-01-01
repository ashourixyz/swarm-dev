---
status: active
parent: nothing-waits-unnoticed
depends_on: []
---

# An expired login is found before a build starts

One goal of `nothing-waits-unnoticed`, whose Problem section gives the evidence.

**Done when:**

1. This epic first names, for each login (gh, the Claude subscription, the Bedrock token, the Foundry token), one command that exits non-zero when the login has expired and reads no secret, tried on a real machine.
   Found on 2027-01-01: gh has `gh api --hostname github.com --include rate_limit`, which costs nothing and tells an expired login (401) and none (exit 4) from being offline. `gh auth status` exits 1 for all three.
   The Claude subscription has `claude auth status`, whose `loggedIn` field is read, since its exit code when logged out could not be tried. It asks no network, so a login the server has ended still passes.
   The Bedrock and Foundry tokens have none: a check would have to send the token. Vertex is left out the same way.
2. Before each build starts, each login that has such a command is checked. When one has expired, no build starts and a login item goes on the list, which notifies at once.
3. A login with no such command is not checked, and `doctor` and the docs say so.
4. A test shows that a build which stops on an expired login gets the login row `waits-list` adds.

Out of scope: renewing a login, reading a token or its expiry, and a login with no safe command to check it.

**Constraints:** the parent's Constraints and Non-goals hold here.

**Areas:** internal/story/build.go:the login step, internal/logins, internal/brief/conduct.go:a login refusal, cmd/swarm/status_waits.go:loginRows, cmd/swarm/lead_notify.go:the login items, internal/doctor/doctor.go:the logins, docs/running.md:an expired login

**Your part:** none.
