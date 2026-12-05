---
kind: code
status: ready
risk: high
touches: [bin/lib/merge.sh:protected_hold, bin/lib/board.sh:protected_paths, bin/swarm.sh:CFG_merge_protected, bin/swarm.sh:load_config, docs/method.md:merge_protected, docs/reference-merging.md:protected, AGENTS.md:merge_protected, tests/merge_protected_setting_test.sh]
estimate_lines: 200
easy: false
---

# `merge_protected = code`: merge reviewed PRs on swarm-dev's own protected Go paths, and still hold the paths that check a merge

The user asked for this on 2026-12-04. With `merge_protected = on`, `swarm.sh merge` merges every reviewed story PR on a protected path. That covers two kinds of path (`protected_paths` in bin/lib/board.sh):

- What checks a merge, in any repo: `.claude/`, `.github/`, `hooks/` and a root `Makefile`, `GNUmakefile` or `makefile`. A PR that changes one of these can weaken the checks it is judged by, such as its own CI.
- swarm-dev's own protected packages (`OWN_PROTECTED`): `internal/guard/`, `internal/merge/`, `internal/release/`, `internal/agentenv/`, `internal/layers/` and `.claude-plugin/`. Most of the Go port lands here.

Add a third value, `code`. Under `merge = agent`, it does not hold a PR whose protected paths are all under `OWN_PROTECTED`, except `.claude-plugin/`, which stays held because the release reads it. It still holds a PR that touches any path in the first group, or `.claude-plugin/`, exactly as `off` does today, and its `held:` line names that path. The merge's line for a PR it lets through names the paths and `merge_protected = code`, as `on` does.

`off` and `on` behave as they do today. An unknown value still fails config loading with a message naming the key and the values it takes.

**Done when:**
- With `merge = agent` and `merge_protected = code`, a fixture story PR that changes only `internal/merge/x.go` merges, and the output names the path and `merge_protected = code`.
- With `code`, a fixture PR that changes `internal/merge/x.go` and `.github/workflows/ci.yml` is held, and the `held:` line names `.github/workflows/ci.yml`.
- With `code`, a fixture PR that changes `.claude-plugin/plugin.json` is held.
- With `code`, a fixture PR whose only protected path is `Hooks/x.sh` (another case of letters) is held.
- `off` and `on` give the same results on these fixtures as they do today.
- `merge_protected = maybe` fails config loading, naming the key and `off`, `on` and `code`.
- Each case is in tests/merge_protected_setting_test.sh and fails when its part of the fix is removed (proved on a worktree copy, as AGENTS.md says).
