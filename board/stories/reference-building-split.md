---
kind: docs
status: ready
depends_on: []
touches: [docs/reference-building.md:Review before closing, docs/reference-review-before-closing.md, docs/reference.md:groups]
estimate_lines: 60
easy: true
---

# The "Review before closing" section gets a file of its own

`swarm.sh optimise` on 2026-12-09 found `docs/reference-building.md:Review before closing` held 1 story for 2,034 minutes in a clash hold in 30 days: stories that change board-only review rules all edit that one section.

Move the section (`docs/reference-building.md`, from its `**Review before closing.**` paragraph) to its own file, `docs/reference-review-before-closing.md`, leave a one-line link in its place, and add the new file to `docs/reference.md`'s list of group files. Change no rule's wording.

**Done when:**
- The section's text is in the new file, word for word, and `tests/doc_check_test.sh` passes.
- Every link that pointed at the section's anchor resolves to the new file.
