---
kind: code
status: ready
fix: true
touches: [bin/lib/reports.sh:fail_lines, docs/reference-building.md:fail lines, tests/fail_lines_test.sh]
estimate_lines: 150
easy: false
---

# `rules-unchecked` asks for a FAIL line only for a test the PR adds, not for every test named on a changed line

`fail_lines` (bin/lib/reports.sh:632) prints `rules-unchecked: <test> has no FAIL line in the PR body` for every test named on a line the PR's diff adds, when the body has no line with both FAIL and that name. Review agents log each one as a `ci` finding. It is the noisiest review source still running: 715 `rules-unchecked` findings in .swarm/findings.tsv, of which 168 were fixed (23%) and the rest declined. Since 2026-11-20, 270 of the 300 `ci` findings were this kind. The declines are side cases: a changed assertion line inside an existing test, a test whose only change is its message, or a case added to an existing table. The builder's brief already requires a FAIL line per Done when item, which is the proof that matters. The user asked on 2026-12-05 to cut this noise, for v0.35.0.

Narrow `fail_lines` to tests the PR creates: a Go `func TestX` whose name the base does not have, a new `tests/*_test.sh` file, or a new check function in one. Skip a test whose name already exists at the base, however its body changed. A moved test stays skipped, as today. The line's wording and the `--reviewer ci rules-unchecked` hint stay as they are.

**Done when:**
- A fixture PR that adds `func TestNew` and changes lines inside an existing `func TestOld` prints a `rules-unchecked` line for TestNew only.
- A fixture PR that adds a new tests/x_test.sh prints a line for it when the body has no FAIL line naming it, and none when it does.
- A fixture PR that only changes existing tests prints no `rules-unchecked` line.
- Each case is in tests/fail_lines_test.sh and fails when its part of the fix is removed (proved on a worktree copy, as AGENTS.md says).
