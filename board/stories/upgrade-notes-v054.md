---
kind: docs
status: ready
depends_on: []
touches: ["docs/running.md:upgrading, and the projects the outside check covers", "AGENTS.md:the waits lines", "README.md:step 3"]
estimate_lines: 40
easy: true
---

# The docs say what a project upgraded from v0.53.0 must do again

A check of main before v0.54.0 found these gaps. Read the code for each before you write it, and keep each to a line or two in the place a user would look.

- A project set up before keeps its CI workflow and pre-commit hook, so neither refuses files under `.swarm/`. Say how to get that: delete the `ci.yml` swarm-dev wrote, run `swarm.sh init` again, and add the hook lines it prints.
- Agents already running keep their old briefs until `swarm.sh upgrade` moves them or they are restarted.
- The outside check and `waits --projects` cover the projects whose lead has run `swarm.sh lead` since v0.54.0, not all projects.
- The outside check keeps the environment it was installed with (PATH, the herdr socket, `SWARM_PROJECTS`): install it again after changing one.
- After a plugin update, the outside check starts again once any `swarm.sh` command has run in the new version.
- `swarm.sh waits --since <time>` is missing from AGENTS.md's list of commands.

Leave docs/running.md's lines on `SWARM_NOTIFY` and on `doctor` alone: other stories change them.

**Done when:** each of the six is in the docs once, in plain words, and true of the code at the PR's head, with file:line in the PR's body.
