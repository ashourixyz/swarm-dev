---
kind: chore
status: ready
depends_on: []
touches: [context7.json, internal/layers/context7_test.go]
estimate_lines: 80
easy: true
---

# Context7 indexes the files another machine needs to run the swarm

`context7.json` sets `folders: [docs, commands]`.
With `folders` set, Context7 always includes only the root README (https://context7.com/docs/library-owners.md), so these are not indexed:

- `AGENTS.md`, `rules.md` and `llms.txt` at the root;
- `skills/swarm-dev/SKILL.md`;
- `templates/docs/`, the board's formats.

An agent on another machine that asks Context7 how to run the swarm gets none of the rules it must not break.

**Scope:**

- Change `context7.json` so Context7 indexes `docs/` (still without `docs/port` and `docs/assets`), `commands/`, `skills/`, `templates/docs/` and the root `AGENTS.md`, `README.md`, `rules.md` and `llms.txt`.
  `folders` takes folder paths only, so leave it empty and name everything else in `excludeFolders`: `board`, `cmd`, `internal`, `tests`, `bin`, `hooks`, `scripts`, `templates/ci`, `docs/port`, `docs/assets`, `.github`, `.claude`, `.claude-plugin`.
  Read the fields at https://context7.com/docs/library-owners.md first, and use only fields that page lists.
- Keep `branch: stable`. Set no `rules`, `url` or `public_key`.
- Name `SECURITY.md` in `excludeFiles`: it is for people who report a flaw.
- Add `internal/layers/context7_test.go`. With an empty `folders`, a new top-level folder would be indexed without anyone choosing it, so the test fails, naming the folder, on a top-level folder git tracks that is neither in `excludeFolders` nor in the test's own short list of indexed folders (`docs`, `commands`, `skills`, `templates`).
- Write no new doc in this story, and change no file Context7 reads.
- Before the PR opens, scan the files this change adds to the index (`AGENTS.md`, `rules.md`, `llms.txt`, `skills/`, `templates/docs/`) for an email address, a home folder path, a person's name and a secret (`gitleaks detect --no-git --source <path>`), and say in the PR what the scan found.
  On 2027-01-01 it found only the repo's public address in the install commands and two `example.com` addresses.
- Submit nothing to Context7: that step is the user's.

**Done when:**
- `context7.json` parses as JSON, uses only fields that page lists, and each folder it names exists.
- The test fails when a tracked top-level folder is in neither list, and when `excludeFolders` names a folder that does not exist. Break each to prove it.
- The PR body holds the scan's result, with no local path and no person's name in it.
