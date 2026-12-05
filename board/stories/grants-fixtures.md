---
kind: code
status: blocked
epic: port-board-readers
port: true
depends_on: [board-store, helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines]
needs: board-store and the helper epics (helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines): this epic is planned ahead of them, so every story waits until they land
touches: [tests/diff_fixtures_grants.sh, tests/speed_list.txt:grants_paths line]
estimate_lines: 240
easy: false
---

# Differential fixtures run swarm.sh grants on a PR touching each protected path, on the bash

Tests-only, on the bash: the one-fixture-per-protected-path cases move here, before any port, so the port PRs change them only if their output changes. New tests/diff_fixtures_grants.sh, each fixture running `swarm.sh grants <PR URL>` against the gh stub, the same command on both trees. In the plugin's own repo: one PR per protected entry: .claude/, .github/, hooks/, root Makefile, GNUmakefile and makefile, internal/guard/, internal/merge/, internal/release/, internal/agentenv/, internal/layers/ and .claude-plugin/. One in another letter case (Hooks/x.sh), which grants does not hold (grants uses the case-sensitive form). Negatives: internal/guardian/x, internal/layersx/y, sub/Makefile, docs/hooks/x. In a foreign repo: an own-repo dir (not held) and .github/ (held). With plugin.json unreadable: an own-repo dir in a foreign repo (held, fails closed). Board-PR plan cases: a plan PR under its HLD, the HLD's text above ## Epics changed, two planned: lines, a draft epic without the epics grant, a plan PR deleting an epic, a PR touching hld/ that is no plan, an unlisted PR touching a non-board file, a PR outside the board's repo. Leave fx_go_paths_grants as it is. Add the speed line `grants_paths` with fixture fx_grants_paths (one representative PR).

**Done when:**
- `tests/diff_run.sh --base origin/main HEAD` runs every new fixture and is clean, on the bash. tests/speed_list.txt's `grants_paths` line names fx_grants_paths, and the speed job passes. The PR body shows from a worktree copy that each fixture can tell bash's answers apart: with `hooks/` dropped from protected_paths, the hooks fixture's output changes, and with plan_head's ## Epics check skipped, the changed-text fixture's output changes.
