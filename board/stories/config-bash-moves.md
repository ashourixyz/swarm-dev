---
kind: code
status: blocked
epic: port-frame
port: true
depends_on: [loop-exit]
needs: the epics this one waits on (loop-exit): this epic is planned ahead of them, so every story waits until they land
touches: [bin/swarm.sh:load_settings, bin/swarm.sh:load_config, bin/lib/config.sh, internal/config/bash_compare_test.go:cut anchors, internal/frontmatter/bash_compare_test.go:writePrelude, docs/port/sites.tsv:load_config rows, docs/port/exit-codes.tsv:load_config rows]
estimate_lines: 190
easy: true
---

# bash's load_config leaves bin/swarm.sh for bin/lib/config.sh, and the two compare tests stop reading bin/swarm.sh's die

Needs no story. bin/swarm.sh must end as a wrapper, and deleting the bash load_config with its comparison test is bash-retired's (the epic's Out of scope). Move load_settings, load_config and their block (bin/swarm.sh:427-549) unchanged to a new bin/lib/config.sh, which bin/swarm.sh sources where they stood. Repoint internal/config/bash_compare_test.go (bin/swarm.sh read at :26, anchors at :38-44) to the new file. internal/frontmatter/bash_compare_test.go's writePrelude cuts die out of bin/swarm.sh and fails when it is gone (:203-213). Give both drivers a test-only die prelude of their own, written in the test as bash's die prints and exits outside a logged command, so neither reads bin/swarm.sh's die, and keep every comparison case. Correct each docs/port row that names bin/swarm.sh's load_config or load_settings. No output changes.

**Done when:**
- (1) bin/swarm.sh has no load_settings or load_config body, and bin/lib/config.sh holds both. (2) go test ./internal/config/ ./internal/frontmatter/ pass, both compare tests with the same number of cases as at the base, and tests/config_test.sh passes. (3) On a worktree copy without .git with die deleted from bin/swarm.sh, both compare tests still pass. On another copy, config's compare test goes red with one die text in bin/lib/config.sh changed, and frontmatter's with one rule of bash's fm broken. The PR quotes the FAIL lines. (4) shellcheck over bin/lib/*.sh, make check and scripts/select-tests.sh --run pass.
