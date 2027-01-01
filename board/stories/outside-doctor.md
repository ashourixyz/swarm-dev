---
kind: code
status: blocked
epic: outside-check
depends_on: [outside-job, notify-doctor, waits-projects]
needs: outside-job (the job's paths, whether it is loaded, and the last-run file), notify-doctor (doctor's last line, which this one follows), waits-projects (the list of projects)
touches: ["internal/doctor/doctor.go:Checks and the outside check", internal/doctor/outside.go, internal/doctor/outside_test.go, cmd/swarm/doctor.go:doctorCmd, cmd/swarm/doctor_outside.go, cmd/swarm/doctor_outside_test.go, "cmd/swarm/doctor_machine_test.go:the exact lines", docs/running.md:doctor]
estimate_lines: 190
easy: false
---

# swarm.sh doctor says whether the outside check is installed, when it last ran and when it will not run

Needs from outside-job: the job's paths and id, whether it is loaded, and the read of the last-run file. From notify-doctor: the order of doctor's lines. The install command its lines name is outside-install's, `swarm.sh outside-check --install`. It builds beside outside-install, outside-run and outside-project-check, and tests with a last-run file it writes itself.

- One more line from a check function of its own, after the notification's, as checkGoCache is, so login-check can add its own later.
- Not installed: `ok: outside check: not installed, so nothing tells you when the lead stops`, then the install command and that it takes the user's yes.
- Installed: `ok: outside check: installed, last ran <N> min ago, runs <version>, the installed one`, from the last whole run. Over 15 minutes since that, or since the install with none, it is `not confirmed: outside check: ...` with why it may be: this machine slept, so run doctor again in 5 minutes, or what the last run wrote. A run in which no project could be checked says that the same way. Never print 0 for a run that has not been.
- The job looks the version up on each run, so the line gives the one it would run now, from its own id in Claude Code's record.
- `missing:`, with what to run: a job file the scheduler has not loaded, no program at its path, or an id, a folder or a binary of the installed version that is gone. A scheduler that could not be asked is `could not be read: <why>`, and not missing.
- Always add when it will not run: while this machine sleeps; on Linux after logout when /var/lib/systemd/linger/<user> is not there, naming `loginctl enable-linger` and never running it; and each project in the file `waits --projects` reads that is in a folder macOS protects: under ~/Desktop, ~/Documents, ~/Downloads, ~/Library/Mobile Documents, ~/Library/CloudStorage or /Volumes. Then each line of the last-run file, which is what the last run could not check.
- With no job file it starts no launchctl and no systemctl. doctor installs, loads and removes nothing.
- Docs: doctor in docs/running.md, and that Linux is not tested.

**Done when:**

- A table test over a fake desktop and a temp HOME gives the exact line and exit for: not installed, installed and run 3 minutes ago, installed 2 minutes ago and never run, installed an hour ago and never run, last run 8 hours ago, every project failed, not loaded, no program, and the installed version gone. The middle three are `not confirmed:` and never `ok:`. Only the last three are `missing:` and exit 1. Print ok for a loaded job that never ran and it goes red.
- A test: after the record names a new version, the line names that one, with no new install. Read the version from the job file and it goes red.
- A test: a listed project under ~/Documents is named as protected, and ones at ~/Documents2 and ~/work are not. Match a bare prefix and it goes red.
- A test for Linux: with no linger file the line says it stops after logout, and with one it does not. Drop the read and it goes red.
- A test: a project the last run could not read is named with its reason. Leave the last-run file's lines out and it goes red.
- A test: with no job file neither stub starts, and doctor_machine_test.go's exact lines hold the not-installed one. Ask the scheduler first and it goes red.
