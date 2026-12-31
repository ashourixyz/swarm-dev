---
kind: code
status: ready
fix: true
loop: true
depends_on: []
touches: [internal/story/build.go:brief, internal/reviewagent/start.go:args, docs/reference-building.md:review agent start]
estimate_lines: 120
easy: true
---

# A review agent will not start on a story whose text changed after its build began

**Scope:**

- Fixes [#3290](https://github.com/ashourixyz/swarm-dev/issues/3290).
- `buildRun.brief` writes `.swarm/briefs/<slug>.story.sha`, the sha256 of the story's text below its front matter, each time it writes the brief. The front matter stays out: a conductor adds to `touches` while a build runs, and that must not stop the review.
- `startRun.args` hashes the same text again. When the hash differs it refuses with the slug, both short hashes, and the two ways out (rebuild; or delete the hash file to keep the build). With no hash file it passes.
- Docs: the review-agent start section of docs/reference-building.md names the refusal and the hash file, one sentence per line.

**Done when:**
- A test starts a review agent for a story whose file changed after a build wrote its hash: the start refuses, names both hashes, and starts nothing. It fails with the check removed.
- A test where only the front matter changed (a longer `touches`) starts as before.
- A test with an unchanged file starts as before, and one with no hash file starts as before.
- A second `buildRun.brief` after the file changed writes the new hash, so a rebuilt story starts its review.
