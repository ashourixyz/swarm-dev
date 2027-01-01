---
status: active
parent: nothing-waits-unnoticed
depends_on: [outside-check, tells-kept]
---

# An expired login is found before a build starts

One goal of `nothing-waits-unnoticed`, whose Problem section gives the evidence.

**Done when:**

1. This epic first names, for each login (gh, the Claude subscription, the Bedrock token, the Foundry token), one command that exits non-zero when the login has expired and reads no secret, tried on a real machine.
   gh has one, `gh auth status`.
2. Before each build starts, each login that has such a command is checked. When one has expired, no build starts and a login item goes on the list, which notifies at once.
3. A login with no such command is not checked, and `doctor` and the docs say so.
4. A test shows that a build which stops on an expired login gets the login row `waits-list` adds.

Out of scope: renewing a login, reading a token or its expiry, and a login with no safe command to check it.

**Constraints:** the parent's Constraints and Non-goals hold here.

**Areas:** internal/story/build.go:the login step, internal/screen/screen.go:the expired login, internal/next/conduct.go:the expired login, internal/next/waiting.go:the login row, internal/doctor/doctor.go:the logins, docs/running.md:an expired login

**Your part:** none, unless a command that checks a login can only be tried while that login has expired.
