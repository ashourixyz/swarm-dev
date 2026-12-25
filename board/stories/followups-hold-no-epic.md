---
kind: code
status: ready
touches: [internal/next]
---

# Check that follow-up stories do not hold an epic open

Left from the safer-faster-swarm epic (finished 2026-12-15), whose Done when said "follow-ups do not hold an epic open". Nobody checked it against main when the epic was cleared. Check whether a story filed from a review's declined finding, or from a conductor's follow-up, can keep its epic on the board after every planned story has merged. If it can, make follow-ups one-offs, or have the epic's finish ignore them.

**Done when:**
- A test: an epic whose planned stories have all merged and that has one follow-up story left is finishable. Falsified by reverting.
