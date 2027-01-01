---
kind: code
status: blocked
epic: outside-check
depends_on: [outside-job, waits-projects]
needs: outside-job (the job's arguments, the names its children get, the last-run file), waits-projects (the list of projects and the run of each)
touches: [cmd/swarm/outside_run.go, cmd/swarm/outside_run_test.go, cmd/swarm/waits_projects.go:waitsProjectsSection, "docs/reference-logs.md:the last-run file"]
estimate_lines: 220
easy: false
---

# Every 5 minutes the job runs the check of each listed project, and ends within a minute

Needs from outside-job: the job's arguments, the names its children get and the last-run file. From waits-projects: waitsProjectsFile and waitsProjectsSection. Copy none of it. It builds beside outside-project-check, and tests with a stub swarm.sh.

- `_outside-run <plugin id> <file>` is the job's own entry. It needs no project, so the binary runs it directly and not through swarm.sh. Run from the job's copy, it finds the installed version in Claude Code's record (plugin.InstallPath) and execs that version's binary with the same arguments, so a fix to anything below reaches a machine with its next update. The installed version's binary reads the list of projects and runs `<installed version>/bin/swarm.sh _outside-check` for each, all at once, with waitsProjectsSection's checks and words.
- Each child gets outside-job's names and no other of the environment, with PATH cleaned again. It also gets SWARMDEV_BIN, the installed version's own binary, so nothing is ever downloaded, and SWARM_GH_VIA, so it is a nested run: no label, no closing line, no gh read for either. SWARM_NOTIFY and SWARM_FORBID_PROJECT pass through when set.
- When the installed version is gone (no record of it, no folder, or no binary in it), start nothing, send nothing, write why in the last-run file and exit 1. doctor shows it.
- The whole run ends at 60 s. The first thing it does is start the timer, which ends every child's process group, writes that the run was cut and exits 1. The handover starts it again. So a read of the list, of Claude Code's record or of a folder that hangs cannot hold it, before or after a child starts. The scheduler starts no second run while one runs, so there is no lock here.
- The last-run file says when the run began, when the last whole one ended, and one line for each project it could not check and why, so a job that runs and checks nothing does not look well.
- It reads no project itself, makes no gh call and sends nothing.

**Done when:**

- A test of `_outside-run` with three projects: one folder gone, one whose run outlives a shortened deadline, one that ends well. It ends in time with no process left, the third ran, and the last-run file names the other two and why. Drop the deadline and it goes red.
- A test: a list of projects that is a FIFO nobody writes to, so its read hangs before any child starts. The run ends within its bound, exits 1 and records no whole run. Start the timer after the read and it goes red.
- A test: after the record names a new version's folder, the next run of the same copy execs that folder's binary and uses its swarm.sh. With the id gone from the record, or no binary there, no child, gh or curl starts, and the last-run file says why. Keep the first folder and it goes red.
- A test: with GH_TOKEN and a made-up variable in the job's own environment, a child sees neither, and sees HOME, the cleaned PATH, GH_CONFIG_DIR, XDG_RUNTIME_DIR and DBUS_SESSION_BUS_ADDRESS. Pass the environment on and it goes red.
