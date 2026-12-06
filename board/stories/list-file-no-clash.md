---
kind: code
status: ready
touches: [internal/touchesrows/clash.go, internal/touchesrows/clash_test.go, bin/lib/touches_rows.py:clash, docs/reference-building.md:clashes, tests/concurrency_check_test.sh:list files]
estimate_lines: 160
easy: false
---

# Stories that only add rows to the same list file no longer wait on each other

Two stories clash when their `touches` name the same file and the same first word of a part. The second waits until the first merges. Over the 30 days to 2026-12-06, `swarm.sh flow`'s holds section counted 13,242 minutes (about 220 hours) of clash holds, against 2,224 for every other hold. Many are on files where each story only adds a row: `docs/port/*.tsv`, `tests/*_list.txt`, `tests/speed_list.txt`, `tests/nopy_list.txt`. Since https://github.com/ashourixyz/swarm-dev/pull/1300, `swarm.sh merge` keeps both sides of a conflict in such a list file, so those holds now buy nothing.

Count no clash between two `touches` entries that both name a file on the list-file set merge's union already uses, whatever their parts. Read that set from where merge reads it, so the two cannot drift. Every other file clashes as today, `bin/swarm.sh:CONFIG_KEYS` and the settings tables included, as two PRs can still conflict there on one line.

First count, from `flow holds` over the same 30 days, the clash minutes whose only shared file was a list file, and put the number in the PR body.

The user set it ready on 2026-12-06, for the next release.

**Lands in Go** (the user's rule, 2026-12-06: new commands and new logic go in Go). The clash rule's new case goes in internal/touchesrows, the Go copy of touches_rows (https://github.com/ashourixyz/swarm-dev/pull/1219), with a Go test. bin/lib/touches_rows.py gets the same few lines while it is still what runs, and the Go comparison test keeps the two the same, so the port to Go changes nothing.

**Done when:**
- The logic is in Go and passes `go test ./...` and the layer checks (`go test ./internal/layers/`); bash adds no logic, only the dispatch, through its bin/ported marker.
- Two ready stories whose only shared touches are list files both start; two that also share a code part still clash. This is in tests/concurrency_check_test.sh.
- The set of list files comes from merge's union rule, and a test changes it in one place and sees both follow.
- The PR body gives the clash minutes the change would have saved over the 30 days to 2026-12-06.
- Each case fails when its part is removed (proved on a worktree copy, as AGENTS.md says).
