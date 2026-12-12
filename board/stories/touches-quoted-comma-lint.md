---
kind: code
status: ready
fix: true
touches: [internal/touchesrows/files.go:entries, internal/touchesrows/files_test.go:quoted comma case, docs/reference-planning.md:touches]
estimate_lines: 100
---

# board-pr and story --strict refuse a touches entry with quotes

Filed from https://github.com/ashourixyz/swarm-dev/issues/1937. The touches parser splits on every comma outside brackets and ignores quotes (bin/lib/touches_rows.py lines 39 to 47, and its Go copy internal/touchesrows/files.go near line 122). So `"x (new): vendored chart, values.yaml, ..."` becomes a bare `values.yaml` and clashes with any other bare `values.yaml`.

Change: board-pr open and story --strict refuse a touches list holding a `"` or `'`, naming the entry and asking for one entry per path, as the two-repo lint does (docs/reference-planning.md, near line 204). Any bash or Python this touches moves to Go in the same PR, as the user asked in the v0.45.0 retro.

**Done when:**
- (1) A Go test: a quoted entry with commas is refused with its text named; an unquoted list passes.
- (2) Breaking the rule turns it red; the PR quotes the `--- FAIL:` line.
- (3) docs/reference-planning.md says it. go test ./... and scripts/select-tests.sh --run pass.
