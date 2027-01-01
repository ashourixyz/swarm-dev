---
kind: code
status: blocked
epic: outside-check
depends_on: [desktop-adapter]
needs: desktop-adapter (Desktop, its adapter and Hidden)
touches: ["internal/iface/desktop.go:the scheduler methods", internal/adapter/desktop/job.go, internal/adapter/desktop/job_test.go, "internal/layers/deadline_test.go:deadlinePrograms and TestDeadlineFixtures", internal/layers/testdata/deadline/bad/internal/rules/job.go, internal/outsidejob/outsidejob.go, internal/outsidejob/outsidejob_test.go, "docs/port/swarm-names.tsv:SWARM_PROJECTS and SWARM_NOTIFY"]
estimate_lines: 250
easy: false
---

# The scheduler's job for the outside check: its text, its folder, and the calls that load and unload it

Needs from desktop-adapter: the Desktop interface, its adapter and Hidden's reasons. Nothing calls this yet: outside-install does.

- Desktop gets three methods: load a job file, unload a label, and say whether it is loaded. On macOS: `launchctl bootstrap gui/<uid> <plist>`, `bootout gui/<uid>/<label>`, which ends a run under way, and `print gui/<uid>/<label>`, whose exit 113 means not loaded. On Linux: `systemctl --user` daemon-reload, `enable --now`, `disable --now` of the timer, then `stop` of the service, which waits until a run under way and its children have ended, and is-active. Each start has a 5 s deadline, and unload then asks every second, for 70 s at most, whether the job has gone. Unload answers one of: gone, still loaded, could not be asked. Add both programs to deadlinePrograms, with a fixture.
- With SWARM_NOTIFY=off, which TestMain sets, all three start nothing and say so, and unload then answers could not be asked. Loading also refuses for any other reason Hidden gives.
- New rules package internal/outsidejob writes the texts: a plist in ~/Library/LaunchAgents with StartInterval 300 and RunAtLoad, or a oneshot service and a timer in ~/.config/systemd/user with OnCalendar=*:0/5 and AccuracySec=10s. Values are escaped for XML and for systemd, and one with a control character, a newline among them, is refused. It also has the path, read and write of the last-run file, $HOME/.swarm/outside-check/ran: the time, then a line for each thing a run could not check.
- The job's environment is a list of names and never the whole environment: HOME, PATH less the gh shim's and the plugin cache's folders and any part that is empty or not absolute, and, when set, HERDR_SOCKET_PATH, GH_CONFIG_DIR, XDG_CONFIG_HOME, SWARM_PROJECTS, DISPLAY, WAYLAND_DISPLAY, XDG_RUNTIME_DIR and DBUS_SESSION_BUS_ADDRESS (notify-send finds the desktop through the last two). No token goes in it. launchd and systemd add these to the manager's own environment, so the same list is exported for outside-run, which gives its children these names alone. The job's working directory is HOME.
- ~/.swarm and ~/.swarm/outside-check must each be a folder of the user's, no symlink, and writable by nobody else. Make outside-check with mode 0700. Refuse an unsafe one and name it, and never change its mode. Files go in by a temp name and a rename in the same folder, so a symlink there is replaced and not followed. Write nothing outside those folders and the scheduler's own.
- Never load or start a real job while you build or test. Put `plutil -lint` of the plist text, which loads nothing, in the PR body.

**Done when:**

- A test: with SWARM_NOTIFY=off, as TestMain sets it, no method starts a stub. Let one method skip the check and it goes red.
- A test: an environment with GH_TOKEN and another made-up variable gives a job text that holds neither name nor value, and a PATH with no gh shim, no plugin cache folder, no empty part and no relative one. Pass the environment whole and it goes red.
- A test: a HOME with a space and an & gives a plist that an XML parser reads back to the same path, and a service file with the same path quoted. So does one with a %, a $, a quote and a backslash, and one with a newline is refused. Drop the escape or the refusal and it goes red.
- TestDeadlineFixtures has a start of launchctl with no deadline. Take the name off the list and it goes red.
- A table test over a temp HOME: a symlink for either folder, one that others can write, and a symlink in place of the program each leave the target outside as it was, and the first two are refused. Follow one and it goes red.
- A test with a stub systemctl that keeps state: unloading while a run is under way returns only once the service has stopped, and no link or unit stays enabled. Stop the timer alone and it goes red.
