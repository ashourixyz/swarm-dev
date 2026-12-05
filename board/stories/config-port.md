---
kind: code
status: blocked
epic: port-board-readers
port: true
depends_on: [board-store, helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines]
needs: board-store and the helper epics (helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines): this epic is planned ahead of them, so every story waits until they land
touches: [cmd/swarm/config.go, cmd/swarm/config_test.go, bin/ported/config, bin/swarm.sh:show_config, bin/swarm.sh:config dispatch arm, tests/diff_fixtures_config.sh, tests/nopy_list.txt:fx_config_body line, tests/speed_list.txt:config_show line, docs/port/exit-codes.tsv:config row]
estimate_lines: 170
easy: true
---

# swarm.sh config runs in Go

Uses internal/config's Keys from config-go and keys.go with TestKeyListsMatchBash, both on main. Add cmd/swarm/config.go: the `config` entry prints `project = <dir>`, then `<key> = <value>    (<source>)` per config.Keys(), from the frame's SWARMDEV_CFG_<key> and SWARMDEV_SRC_<key>. binary_run already passes board_dir and repos_dir resolved, as show_config shows them (bin/lib/binary.sh:362-391), so the Go derives neither. `config <key>` prints one value; `config project` prints the project; an unknown key dies `unknown key '<k>' (known: project <keys>)`. Delete show_config and its dispatch arm. Add bin/ported/config; config is already in READ_ONLY_COMMANDS. Fix docs/port/exit-codes.tsv:74 to name the Go. Public fixture fx_config_show in tests/diff_fixtures_config.sh runs `swarm.sh config` and `swarm.sh config <key>` on both trees, with repos_dir relative and unset. Body fixture fx_config_body runs the tree's binary directly with the SWARMDEV_ frame set by the fixture, never through swarm.sh (its frame starts awk, port-frame's), drops stdout, stderr and status, and runs nothing on a tree with no bin/ported/config, as finished-binary's body fixture does (board/stories/finished-binary.md:18); on a tree with the marker it fails if the entry exits non-zero or prints nothing.

**Done when:**
- bin/swarm.sh has no show_config. tests/config_test.sh passes. `tests/diff_run.sh --base origin/main HEAD` is clean for fx_config_show and fx_config_body. tests/nopy_list.txt has `fx_config_body python3 awk sed perl` and tests/nopy_test.sh passes. tests/speed_list.txt's `config_show` line names fx_config_show and the speed job passes. docs/port/exit-codes.tsv:74 names cmd/swarm/config.go. The PR body has FAIL lines from a worktree copy with the source column dropped, and with repos_dir read from the cwd instead of the frame.
