---
kind: code
status: ready
fix: true
depends_on: []
touches: [tests/port_locks_test.sh]
estimate_lines: 20
easy: true
---

# port_locks_test.sh fails on macOS on a gzipped test fixture

On 2026-12-10, `make test TESTS=tests/port_locks_test.sh` on main failed in 1 second on this Mac:

```
awk: towc: multibyte conversion failure on: '…'
 input record number 1, file internal/outcomesrows/testdata/logs/archive/2026-10-01-merged-story-whose-name-is-longe-s-cut.jsonl.gz
```

The scan at tests/port_locks_test.sh:280-283 feeds every file under cmd/ and internal/ to awk, gzipped fixtures included. macOS's awk fails on bytes that are not valid UTF-8 under a UTF-8 locale; Linux's awk does not, and the macOS CI job does not run this file. Skip files that are not text (or `testdata/` folders), or run the scan's awk under `LC_ALL=C`.

**Done when:**
- `make test TESTS=tests/port_locks_test.sh` passes on macOS with a UTF-8 locale, and on Linux.
- A fixture holding a gzipped file under internal/ is part of the test, and the scan still finds every lock in the text files.
- The fixture case goes red when the fix is removed, proved on a worktree copy without .git; the PR quotes the FAIL line.
