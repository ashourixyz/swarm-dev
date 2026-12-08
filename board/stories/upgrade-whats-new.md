---
kind: code
status: ready
epic: v041-fixes-speed
fix: true
depends_on: []
touches: [internal/whatsnew/, cmd/swarm/whats_new.go, bin/ported/_whats-new, bin/lib/lifecycle.sh:upgrade whats new call, docs/reference-lead.md:upgrade whats new]
estimate_lines: 160
easy: false
---

# swarm.sh upgrade tells the lead what changed between the old version and the new one

The user asked on 2026-12-08 for this release. When a machine upgrades, nothing tells the lead what the new version changed, so a lead keeps working around gaps a release already closed. Each release's notes already say what every project gets: the GitHub release body (the release PR's body), under `## What every project gets on upgrade`.

A new Go entry, `_whats-new <old> <new>`, in internal/whatsnew with wiring in cmd/swarm/whats_new.go: it reads the release notes for each tag after `<old>` up to `<new>` (through gh, with a deadline, `gh release view v<x.y.z> --json body`), takes each one's `## What every project gets on upgrade` section, and prints them newest first, headed by the version, then one line naming the release pages. Off the network or when gh fails, it prints the release page links alone and exits 0, so an upgrade never fails for it. `swarm.sh upgrade` calls it once, after the plugin updates and before it moves the agents, with the version it upgraded from and to; this is a one-line bash call that port-upgrade carries into Go, and the PR says so.

**Done when:**
- A Go test with a gh stub: an upgrade from 0.38.0 to 0.40.0 prints v0.40.0's then v0.39.0's section, each headed by its version; a gh failure prints the links and exits 0; a release body with no such section prints its link.
- tests/upgrade_test.sh shows the section in an upgrade's output, with a gh stub.
- docs/reference-lead.md's upgrade entry says it prints what changed, one sentence.
- Each case fails when its part is removed (proved on a worktree copy, as AGENTS.md says).
