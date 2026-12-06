---
kind: code
status: ready
touches: [bin/lib/board.sh:unblock stacked, bin/settings/stack_on_clash, docs/reference-building.md:Stacked builds, tests/backlog_test.sh:stack on clash]
estimate_lines: 220
easy: false
---

# With stack_on_clash = on, a story that clashes with an open PR starts on top of it instead of waiting

A ready story whose `touches` clash with an open PR's story waits until that PR merges. Over the 30 days to 2026-12-06 those waits came to about 220 hours. A story that `depends_on` an open PR already starts stacked on its branch, and since https://github.com/ashourixyz/swarm-dev/pull/1334 it restacks once its parent merges.

Add `stack_on_clash = off | on`, default `off`. With `on`, a ready story whose only reason to wait is a clash with one open PR starts stacked on that PR's branch, as a stacked `depends_on` build does, and its PR body says `Merge after <that PR>`. A clash with two or more open PRs still waits. The trade is a later merge of main for less waiting. Try it on one epic first, and compare clash-hold minutes and merge-ins per PR (`flow merge_ins`) against the epic before it.

The user set it ready on 2026-12-06, for the next release.

**Done when:**
- With `on`, a story clashing with one open PR starts stacked on its branch. With `off`, or with two clashing PRs, it waits as today. These are in tests/backlog_test.sh.
- The setting is its own file under bin/settings/ (since https://github.com/ashourixyz/swarm-dev/pull/1380) and in docs/method.md's settings table.
- Each case fails when its part is removed (proved on a worktree copy, as AGENTS.md says).
