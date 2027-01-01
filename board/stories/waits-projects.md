---
kind: code
status: blocked
epic: waits-list
depends_on: [waits-command]
needs: waits-command (swarm.sh waits and its form registry)
touches: [internal/projects/projects.go, internal/projects/projects_test.go, cmd/swarm/waits_projects.go, cmd/swarm/waits_projects_test.go, "cmd/swarm/lead_cmd.go:claim, takeBack and settle", "cmd/swarm/lead_cmd_test.go:the projects file", cmd/swarm/main_test.go:mainKeepOff, docs/port/swarm-names.tsv, bin/readonly/lead, "cmd/swarm/usage.txt:waits --projects", "docs/reference-lead.md:swarm.sh lead", "docs/reference-building.md:waits --projects", "AGENTS.md:the names TestMain sets empty"]
estimate_lines: 300
easy: false
---

# swarm.sh waits --projects lists every project on this machine

Needs from waits-command: `swarm.sh waits`, run once for each project, and the form registry.

- The list is one plain file, $HOME/.swarm/projects: one absolute path a line, nothing else. New package internal/projects reads it and adds to it through iface.Store. outside-check reads the same file.
- `swarm.sh lead` adds the project wherever the session ends as the lead: took, took over, rekeyed, took back, and the three places it already leads (cmd/swarm/lead_cmd.go:188, :191 and takeBack). A refused or superseded session, an agent and a folder with no board add nothing.
- Read first and append only when the path is missing. A new line is said on stderr. A failed add is one warning there, and the claim's line and exit stay the same. $HOME/.swarm must be a folder this user owns and no symlink, as ghEnvSharedLevel checks (cmd/swarm/gh_env.go:138).
- SWARM_PROJECTS names another file, and set empty it is off. TestMain sets it empty, so no test writes the real $HOME. It needs its row in docs/port/swarm-names.tsv.
- `--projects` prints each path, then that project's section from a child `swarm.sh waits` with SWARM_PROJECT set, as lead_stop.go:291 runs one. Run them at the same time, bound each, and print in the file's order. Clear the SWARM_ names mainGhEnv set for this project, so a child uses its own caches and log.
- Name what cannot be listed: `gone: no such folder`, `no swarm config there`, or `could not be read: <why>`. With no file, say `swarm.sh lead` adds each project. Reading never removes a line.
- swarm.sh handover copies only from the project's .swarm/, so the file stays on this machine: test it, change nothing there.
- Docs: `swarm.sh lead` in docs/reference-lead.md, bin/readonly/lead's line, usage.txt, docs/reference-building.md.
- The file itself must be a regular file, or missing, with SWARM_PROJECTS too: refuse a symlink or anything else with the same one warning, and open it so that a link put there meanwhile is not followed.

**Done when:**

- A table test over lead: each of the paths that end as the lead leaves the project in the file once, and a second run adds nothing. Drop the add on the already-leads path and it goes red. A refused session, an agent and a boardless folder leave no file.
- A test: a file that cannot be written gives one warning, and lead's stdout and exit are as without it.
- A test with three listed projects, one of whose folders was removed: two sections in file order, and the third named as gone. Skip the missing one and it goes red.
- A test: a child that fails or runs out of time is named with why, and the others still print.
- A test: with `SWARM_PROJECTS` empty, as TestMain sets it, a lead run with HOME at a temp folder leaves nothing there. TestMainKeepsOffThePanesProject checks the name.
- A test: a handover of a project leaves the projects file out.
- A test: a projects file that is a symlink to another file gives one warning and leaves that file unchanged, by the default path and by SWARM_PROJECTS. Check only the folder and it goes red.
