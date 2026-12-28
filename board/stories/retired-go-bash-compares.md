---
kind: code
status: blocked
epic: bash-retired
port: true
depends_on: [frame-go-wire]
needs: frame-go-wire: no bash runs the functions these tests compare with.
touches: [internal/unblockscan/bash_compare_test.go, internal/reportwindow/bash_compare_test.go, internal/boardstate/epic_compare_test.go, internal/boardstate/story_compare_test.go, internal/framefields/fields_test.go, internal/release/bash_compare_test.go, docs/port/tests.tsv:rows of these tests]
estimate_lines: 260
easy: false
---

# Five Go packages stop comparing themselves with bin/lib's bash

Needs frame-go-wire (no bash runs these functions any more). The Go tests in internal/unblockscan, internal/reportwindow, internal/boardstate, internal/framefields and internal/release that run a bin/lib file fail once bin/lib is gone (retired-lib-readers' rehearsal, 2026-12-28), and no other story owns them. retired-fm-bash, retired-config-bash and retired-append-event-bash do the same for frontmatter, config and events; follow their method: on the base, record what the bash prints as golden values, make the test read those, and delete the bash run. A test whose cases another Go test already holds goes, with that test named. Correct the touches first if a file here has another name on the base.

**Done when:**
- (1) No test in the five packages reads or runs a file under bin/lib but binary.sh. (2) go test passes on the five packages, on the PR's tree and on a copy with its own `git init` and every bin/lib file but binary.sh deleted. (3) On a worktree copy, each new golden goes red with one value changed; the PR quotes the FAIL lines. (4) scripts/select-tests.sh --run passes, and docs/port/tests.tsv's rows say what became of each test.
