---
kind: code
status: ready
depends_on: []
touches: ["internal/merge/holds.go:HoldRelease", "internal/merge/holds_test.go:release freeze cases", "cmd/swarm/merge_checks.go:releaseFreeze", "tests/merge_freeze_test.sh", "scripts/test-map.tsv:tests/merge_freeze_test.sh row", "docs/reference-merging.md:release freeze lines", "AGENTS.md:The lead release freeze line"]
estimate_lines: 180
easy: false
fix: true
loop: true
---

# swarm.sh merge holds every non-release merge while the lead's release freeze file is there

The lead freezes merges for a patch by sending each conductor a note. Review agents run their own `swarm.sh merge` and never read those notes. On 2026-12-25 three review agents merged #2855, #2859 and #2861 at 12:37–12:42Z, after the v0.48.11 freeze and after the release checks had started on 717ff63. The checks then no longer matched main, and #2861, a non-fix, blocked the patch.

Make the freeze a file that `swarm.sh merge` reads, so every merge sees it whoever runs it:
- `.swarm/release-freeze` holds one line, `<version> <time>`. The lead writes it with the Write tool, and deletes it to lift the freeze.
- While it exists, every `swarm.sh merge` except `--release` refuses before it queues anything. Story, `--lead`, `--board` and fix-main merges all refuse. The refusal is `held: release freeze for v<version> since <time>; rerun this merge after the lead lifts it`, it exits 1 and it changes nothing on GitHub.
- A review agent treats that line as its stop for a hold it cannot clear: it stops with its passed head recorded, as for any other merge hold, so the conductor or lead reruns `swarm.sh merge --head <passed head> <url>` once the file is gone.
- A file with no parsable line still holds, and the refusal says the file cannot be read (fail closed).

Docs: the freeze's lines in docs/reference-merging.md beside `merge --release`, and one line under AGENTS.md § The lead naming the file. Make both new lines, never lengthen an existing one.

**Done when:**
- go test ./internal/merge/: with the file there, a story merge, a `--lead` merge, a `--board` merge and a fix-main merge are each refused with the held line, and `--release` is not. With the file gone they pass as today. An unreadable file holds.
- tests/merge_freeze_test.sh, with gh stubbed: a story merge with the file there makes no `pr merge` and no queue call and prints the held line. After `rm`, the same merge calls `pr merge`.
- On a worktree copy without .git, dropping the hold and dropping the `--release` exemption each go red, and the PR quotes the FAIL lines.
- gofmt -l . prints nothing. go vet ./..., errcheck, go test ./... and scripts/select-tests.sh --run pass.
