---
kind: code
status: blocked
epic: port-release
risk: high
port: true
depends_on: [readers-exit]
needs: the epics this one waits on (readers-exit): this epic is planned ahead of them, so every story waits until they land
touches: [internal/merge/pyexport.go, internal/merge/pyexport_test.go, internal/merge/testdata/pyexport.json]
estimate_lines: 140
easy: false
---

# Go that nothing new runs yet: internal/merge exports Python's int() and json.dumps with sorted keys

Needs no story. internal/merge (protected) already holds Loads, Repr and Dumps (internal/merge/pyvalues.go:92,370,379) and pyInt (internal/merge/stop.go:406), Python's int(str) with its Unicode digits and whitespace. release-check-go needs json.dumps(v, sort_keys=True) and int(), and version-switch needs int(): add one new file, internal/merge/pyexport.go, with PyInt (pyInt, exported, its ValueError text kept) and SortedDumps (json.dumps(v, sort_keys=True): Dumps with each object's keys sorted by code point, as Python sorts str keys, at every depth). Both call what the package has: no second copy. risk high: a protected package, so the user merges it. Cases recorded from python3 into internal/merge/testdata/pyexport.json, so the test outlives the Python: int() of '1', ' 1 ', '+1', '-0', '1_0', '1__0', '١٢' (Arabic-Indic digits), '', 'a', '1.0'; json.dumps(sort_keys=True) of nested objects with keys out of order, a non-ASCII key, a repeated key, NaN, 1.0, -0.0, and true beside 1.

**Done when:**
- `go test ./internal/merge/` passes with a case per recorded want.
- On a worktree copy without .git each break fails a case, and the PR quotes the FAIL lines: SortedDumps sorting only the top level; PyInt reading only ASCII digits.
- `go test ./internal/layers/` passes: internal/merge imports only the protected packages, internal/iface and internal/clock.
