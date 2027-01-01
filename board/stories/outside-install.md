---
kind: code
status: blocked
epic: outside-check
risk: high
depends_on: [outside-job]
needs: outside-job (the scheduler methods, the job's text and paths, the folder's checks, the last-run file)
touches: [internal/plugin/installed_at.go, internal/plugin/installed_at_test.go, cmd/swarm/outside_install.go, cmd/swarm/outside_install_test.go, "cmd/swarm/usage.txt:swarm.sh outside-check", "AGENTS.md:Commands, swarm.sh outside-check", "docs/running.md:The outside check", "docs/reference-logs.md:asked= on outside-check --install"]
estimate_lines: 260
easy: false
---

# swarm.sh outside-check --install puts the check in the system's scheduler, and --remove takes it out

Needs from outside-job: the Desktop methods, the job's text and paths, the folder's checks and the last-run file.

- Two forms: `swarm.sh outside-check --install --asked-file <file>` and `swarm.sh outside-check --remove`. Anything else prints the usage and exits 2. doctor, tidy, next and the watcher never run it. Both forms refuse an agent's session by its environment, as `swarm.sh lead` does.
- --install takes the user's yes as merge and doctor do (merge.AskedWords, AskedField, AskedUnread) and logs the words in asked= on its own `outside-check` line. With no words it writes and loads nothing.
- The job runs `$HOME/.swarm/outside-check/swarm _outside-run <plugin id> <installed_plugins.json>` every 5 minutes. That program is a copy of `<installed folder>/swarm`, written beside and renamed, which no plugin update removes. Refuse when this process is another file than that one, as with SWARMDEV_BIN set, since a file nobody checked would then run for good. On each run the copy only finds the installed version and hands over to it (outside-run), so an update needs no new install. outside-run adds `_outside-run`. Refuse --install when this binary has no such command, so no release loads a job that cannot run.
- The id is the one whose installPath is this copy's folder, matched whole. Then plugin.InstallPath(record, id) must give the same folder, as the job asks it: it takes one user-scope entry alone. The record's path must be absolute. With any of these wrong, refuse: restart Claude Code after an update, or run it from the installed plugin and not a checkout.
- Docs: a section The outside check in docs/running.md (what it makes, how to remove it, to remove it before uninstalling the plugin, that macOS shows a notice of its own about a background item, and that Linux is not tested), usage.txt, AGENTS.md's Commands and docs/reference-logs.md.
- Never install, load or start the job while you build.
- Over an old install: read Hidden and every other reason to refuse first, so a refusal leaves the old job loaded. Then unload, write, load.
- When unload does not answer gone, both forms keep every file, say why and exit 1. So the files never go while the scheduler still holds the job.
- --remove unloads first, also when a folder is unsafe. It then deletes only inside folders that pass outside-job's check, and names what it left.
- A load that fails, also one that enabled its unit first, unloads and removes what this run wrote. Both forms print each file and step. --remove takes out the job file, its links, the program, the last-run file and its folder once empty, then reloads systemd, works with any part missing, and says when nothing was installed.

**Done when:**

- A test with a temp HOME and a stub launchctl and systemctl, for macOS and for Linux on either machine: --install writes the job file and the copy, loads once, and its event line has the words in asked=. Parsed back, the job names the copy, `_outside-run`, the id and the record's absolute path. --remove unloads once and leaves none of those files. Skip the unload and it goes red.
- A test: --install with no --asked-file, an empty file and a missing one each exit non-zero, write nothing and start neither stub. Drop the check and it goes red.
- A test: both forms with SWARM_AGENT or SWARM_GH_CALLER set are refused and start neither stub. Drop the check and it goes red.
- A test: a load that fails leaves no job file and no copy from that run, and says why. Keep the job file and it goes red.
- A test: a copy whose folder no record names is refused, and so is one whose path only starts as a recorded one does. Match by prefix and it goes red.
- A test with stubs that keep state: a second --install over a loaded job unloads it first and ends with one job, and a load that fails after it enabled the unit leaves nothing loaded, linked or written. Skip either unload and it goes red.
- A test: an unload that fails, one that is still loaded at its limit, and SWARM_NOTIFY=off each leave every file in place and exit 1, for --remove and for a second --install. Delete first and it goes red.
- A test: with a folder that others can write, --remove still unloads, deletes nothing in it and names it. Refuse before the unload and it goes red.
- A test: with SWARMDEV_BIN naming another file, with a project-scope entry for this folder, with a relative record path, and with no `_outside-run` in the binary, --install is refused and starts neither stub. Drop any of the four checks and it goes red.
- A test: a second --install that Hidden refuses leaves the first job loaded and its files as they were. Unload first and it goes red.
