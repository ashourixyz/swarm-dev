---
kind: chore
status: ready
depends_on: []
touches: [context7.json]
estimate_lines: 20
easy: true
---

# A context7.json limits what Context7 indexes to the user docs

**Scope:**

Context7 indexes every text file of a public repo unless `context7.json` at its root says otherwise. Here that would take in the board and over 1,000 test data files under `internal/`.

- Add `context7.json` by the fields at https://context7.com/docs/library-owners.md: `$schema`, `projectTitle`, `description`, `branch: stable`, `folders: [docs, commands]` and `excludeFolders: [docs/port, docs/assets]`. The root README is always indexed. Set no `rules`, `url` or `public_key`.
- Submit nothing to Context7: that step is the user's.

**Done when:**
- The file parses as JSON, uses only fields that page lists, and each folder it names exists.
