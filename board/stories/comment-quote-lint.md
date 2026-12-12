---
kind: code
status: ready
touches: [scripts/lint:comment quote check, tests/lint_test.sh:comment quote case]
estimate_lines: 120
---

# make check flags an apostrophe in a comment inside a quoted program or a multi-line $( )

From the v0.45.0 retro (memory note swarm-dev-comment-inside-quoted-program; PRs 1600, 1820 and 1828). A bash "# comment" with an apostrophe inside a single-quoted `perl -e`, `awk` or `bash -c` program ends the quote, and inside a multi-line `$( )` or `< <( )` it breaks macOS bash 3.2. `bash -n` passes both, and only a test that runs the code goes red, sometimes silently (diff_run's gh shim).

Change: scripts/lint gains a check over bin/ and tests/ shell files: a comment line holding an apostrophe inside a single-quoted program, a multi-line `$( )` or a `<( )` fails, naming file and line. A line may end `# quote-in-comment: ok, <why>`. It passes origin/main as it stands, or the PR fixes each line it finds.

**Done when:**
- (1) tests/lint_test.sh cases: each of the three forms with an apostrophe fails; without one, or with the ok marker, passes.
- (2) Breaking each rule turns its case red; the PR quotes the FAIL lines.
- (3) make check passes on the branch.
