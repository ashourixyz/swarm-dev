---
kind: chore
status: ready
port: true
depends_on: []
touches: [tests/diff_fixtures_, scripts/test-map.tsv, AGENTS.md:speed run]
estimate_lines: 9000
---

# Delete the test fixture code nothing runs any more

The comparison run that `tests/diff_fixtures_*.sh` were written for is gone (#3121). 170 of those files are left, 24,331 lines.
The speed run (`tests/speed_run.sh` over `tests/speed_list.txt`) still needs some, and so do some bash and Go tests, which source a file or run its helpers.
A trace on 2026-12-30, from the speed list, the tests and code run as a file is sourced, through each helper they call, found 1,416 of the 1,978 functions unused, about 8,500 lines before their comments. 22 files have no used function at all. The trace matched names as text, so check it, not trust it. The user agreed on 2026-12-30 to delete what nothing uses.

**Scope:**
- Work out what is used from what runs: each `fx_` function `speed_list.txt` names, each fixture file a test sources, and every helper those call, in whichever file it sits. `speed_run.sh` sources every fixture file by a glob, so a helper may be used from another file with no `source` line.
- Delete the fixture files nothing uses, and in the files that stay, each `fx_` function and helper nothing uses.
- Keep the speed run, its list and every command it times. Keep every `*_test.sh` and every Go test.
- Fix the comments, `scripts/test-map.tsv` rows and docs that name a deleted file, and the `diff_run.sh` comments in the files that stay.
- Change no Go file. A command or comment only a deleted fixture used is named in the PR: delete-dead-go-entries removes it.
- `swarm.sh merge` refuses a PR of over 300 files, so stay under that.
- This story's `touches` lists each `tests/` path the PR changes, by its exact path, before the PR is ready: the patch check reads it.

**Done when:**
- The PR lists what it deleted with how each was shown to be unused, and the lines before and after.
- `tests/speed_run.sh` finds a fixture for every name in `tests/speed_list.txt`, and CI's speed shards time the same commands as before and pass.
- `git grep` finds no mention of a deleted file outside board/, docs/hld, past records and Go comments.
- CI is green with no test deleted or skipped.
