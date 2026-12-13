---
kind: code
status: ready
epic: hold-reasons
risk: high
touches: [internal/costsdiff/costsdiff.go, internal/costsdiff/costsdiff_test.go, scripts/test-map.tsv:internal/costsdiff row]
estimate_lines: 150
easy: false
---

# costs_diff's rule in Go, for grants to read

New package internal/costsdiff: Path(diff string) string, the first file in a unified diff whose added or removed lines include a costs: line or a block-list line under one, read as bash's costs_diff reads it (bin/lib/board.sh:2485-2498). A `diff ` line clears the file and the key. A `--- ` or `+++ ` line sets the file, less its a/ or b/, unless that side is /dev/null. An @@ line sets the key to the text after its second @@, lower-cased. Each other line that starts with a space, + or - is read past that first byte: a blank or # comment line is skipped; one that starts with a space or a dash carries the key on; any other sets the key to itself, lower-cased. A + or - line matches when it starts costs: or carries a key that starts costs:. It is the package costs-diff-go (port-reconcile) planned (board/stories/costs-diff-go.md touches). A lead step makes that story depend on this one and reuse Path, keeping only the `_costs-diff` entry, bash's binary_run line and its differential fixture. grants-money-hold runs it. Nothing else does yet, and merge's awk stays in place until costs-diff-go, which compares the two. risk high: it becomes merge's money rule once costs-diff-go lands. Add the test-map row `internal/costsdiff/**`, mapping to tests/grants_test.sh plus the shared tail the protected row carries (scripts/test-map.tsv:126). No docs: nothing a user runs changes. Read it exactly as the awk does (skeptic on the plan): split the diff on "\n" with strings.Split or strings.Lines, never bufio.Scanner, whose 64 KB line cap would stop at a long line (a lockfile, an SVG) and miss a later costs: line, a fail-open. Take the file as awk's $2, the first run of non-space after the marker, stripping a/ only on --- and b/ only on +++. Skip a line when its text after leading space, tab, CR, VT or FF is empty or starts with #, so an indented `+  # note` under costs: carries nothing. Strip one optional space after the second @@. Put the internal/costsdiff test-map row before the `go.mod go.sum cmd/** internal/**` tail row (scripts/test-map.tsv:566), since the first matching row wins.

**Done when:**
- (1) internal/costsdiff/costsdiff_test.go: a table of diffs, each want recorded by running bash's costs_diff on the same diff, with the commands in the PR. It covers a costs: line added; one removed; an unchanged costs: line beside another changed line (no match); a block-list item added under costs:; a key past the hunk's context, taken from the @@ line; a comment line and a blank line skipped; a key in capitals; a /dev/null old side and a /dev/null new side; two files with the match in the second; no match, which gives ""; a line over 64 KB in file 1 with the costs: match in file 2; a path with a space; and an indented # comment under costs:.
- (2) On a worktree copy without .git, breaking each rule (the @@ key, the block-list carry, the comment skip, the /dev/null side, and the split swapped for bufio.Scanner) turns its case red; the PR quotes the FAIL lines.
- (3) gofmt, go vet, errcheck and go test ./... pass, internal/layers included: the package starts no process and reads no file.
