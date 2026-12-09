---
kind: code
status: ready
depends_on: []
touches: [internal/scarreview/, cmd/swarm/scar_review.go, bin/ported/_scar-review, internal/optimise/scar.go, docs/reference-lead.md:upgrade scar review]
---

# An upgrade reviews the lead's memory notes and CLAUDE.md for workarounds the new version no longer needs

The user asked on 2026-12-08, for a later release. A lead that keeps a swarm running gathers "scar tissue": memory notes and CLAUDE.md lines that work around swarm-dev's gaps (slow local tests, restarting idle reviewers, readying stories by hand). Once a release fixes the gap, the note is dead weight that still steers the agent. On 2026-12-08 the lead retired one such note by hand after the release that fixed it (swarm-dev-local-tests-slow-on-this-mac, retired by https://github.com/ashourixyz/swarm-dev/pull/1587).

When `swarm.sh upgrade` (and `swarm.sh optimise`, on demand) runs, a new Go entry reads, on this machine only:
- the project's Claude Code memory folder (`~/.claude/projects/<project>/memory/`) and the user's `~/.claude/CLAUDE.md` and the project's `CLAUDE.md`, and only the notes and lines that name swarm-dev, swarm.sh, a swarm-dev command or setting, or the project's board;
- the installed version's AGENTS.md, docs/ and release notes since the version it upgrades from.

For each such note or line it reports one of: **covered** (a change in the new version does what the note works around, naming the PR or the doc line), **still needed** (nothing covers it), or **unclear**. It changes nothing by itself:
- for a covered one, it asks the user whether to delete the note or line, and deletes it only on a yes, keeping a copy;
- for a still-needed one, it offers to draft a GitHub issue against swarm-dev for the user to review and file, so the fix lands in swarm-dev and the note can go later.

Privacy: the notes and CLAUDE.md are the user's private files. The review runs locally, sends nothing off the machine, quotes no note in an issue without the user's review, and never reads a credential or key file. `swarm.sh optimise` lists the count of covered and still-needed notes as one finding, with the review as its fix.

It lands in Go (a new binary entry with its rules in internal/scarreview).

**In Go (lead, 2026-12-09):** new logic lands in Go, as a binary entry under `cmd/swarm/` with its marker in `bin/ported/` and its rules in a package under `internal/`; the bash it replaces keeps only the call, as AGENTS.md asks while the port runs. Issue https://github.com/ashourixyz/swarm-dev/issues/1691 asks for the same: after update installs a new version, list the swarm-dev memory notes (chosen as retro's memories list is) beside the release's fixed lines since the old version, and ask the lead to update or delete each one a fix makes stale.

**Done when:**
- A Go test over a fixture memory folder, CLAUDE.md and a fake installed AGENTS.md and release notes: a note a change covers is reported covered with the PR it names, one nothing covers is still needed, and one with no swarm-dev word is skipped.
- Deleting asks first and keeps a copy; a no leaves the file as it was, in a test.
- The issue draft is shown to the user and filed only on a yes, in a test with a gh stub.
- Nothing in a test sends a note's text anywhere but the user's own terminal and, after a yes, the issue.
- Each case fails when its part is removed (proved on a worktree copy, as AGENTS.md says).
