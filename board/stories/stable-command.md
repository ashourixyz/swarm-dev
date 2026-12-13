---
kind: code
status: blocked
epic: stages-and-releases
depends_on: [stable-rules, stable-reads]
needs: stable-rules: the before and after checks and the three commands. stable-reads: the reads and their named errors.
touches: [cmd/swarm/stable.go, cmd/swarm/stable_test.go, bin/ported/stable, bin/readonly/stable, tests/readonly/stable, bin/swarm.sh:usage line for stable, scripts/allow/stage-3/stable-command.md, scripts/test-map.tsv, docs/reference-merging.md:§ Commands - swarm.sh stable, docs/reference-merging.md:§ Publishing a release - the stable line, docs/lead-by-hand.md:Moving stable section, AGENTS.md:§ Commands - Moving work - the stable item]
estimate_lines: 190
easy: false
---

# swarm.sh stable <tag> checks a tag and prints the three commands that move stable

Needs stable-rules: the before and after checks and the three commands. Needs stable-reads: the reads. New entry cmd/swarm/stable.go, with marker bin/ported/stable. It writes nothing but a temp dir it removes, so it also gets bin/readonly/stable, whose line says so, and an empty tests/readonly/stable (bin/swarm.sh:915-922). `swarm.sh stable <tag>` makes the reads, parses them (stable-parse) and judges them (stable-rules). It prints each miss and exits 1, or prints the three commands and exits 0. `swarm.sh stable --after <tag>` exits 1 unless both refs are on the tag and the ruleset reads active. A bad tag exits 2 before any call, and a failed or cut read exits non-zero naming it, never a pass. It never changes a ruleset and never pushes. Its new usage line changes fx_usage, so scripts/allow/stage-3/stable-command.md names that hunk. Docs: a block in docs/reference-merging.md § Commands; a line beside `The workflow never moves stable` in § Publishing a release; a Moving stable section in docs/lead-by-hand.md, which says to run --after once the third command has run; an item in AGENTS.md's Commands list. Tests stub gh and git, and nothing runs it against the real repo in a loop (AGENTS.md:396-402).

**Done when:**
- cmd/swarm tests with a fake code host and repo: a good tag prints the three commands and exits 0. A tag with no assets, a binary whose attestation verify fails, and prerelease elsewhere each exit 1 naming it.
- --after exits 1 with stable elsewhere and with the ruleset in evaluate, and 0 with both refs on the tag and the ruleset active. A failed read and a cut read each exit non-zero naming it, and `v1/../x` exits 2 with no call made. Each case is shown red by breaking it.
- In every case the test asserts the exact list of calls the entry made: no gh call with -f, -F, --field, --raw-field or --input, every gh api call with --method GET, and no git call but ls-remote.
- The PR quotes one run of each against the real repo, after `gh api rate_limit`: `swarm.sh stable <the tag prerelease is on>` and `swarm.sh stable --after v0.47.2`, each with its output and exit. It runs none of the printed commands.
- doc_check_test.sh, the usage text and the marker agree. tests/events_test.sh passes with tests/readonly/stable. The PR's diff-run passes with its allow entry.
