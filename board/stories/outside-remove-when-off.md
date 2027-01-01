---
kind: code
status: ready
depends_on: []
touches: ["internal/adapter/desktop/job.go:jobUnload, JobLoaded and ReloadJobs", "internal/adapter/desktop/job_test.go:SWARM_NOTIFY off", "docs/running.md:The outside check, turning it off"]
estimate_lines: 50
easy: true
---

# The outside check can be removed with SWARM_NOTIFY=off

`SWARM_NOTIFY=off` turns notifications off. It also makes `swarm.sh outside-check --remove` refuse, as `jobUnload` and `JobLoaded` (`internal/adapter/desktop/job.go`) stop on it.
The scheduler's job never gets that variable, so it goes on notifying, and a user who set it in their shell profile cannot remove the job.

Asking about a job, unloading it and reloading it show nothing, so `SWARM_NOTIFY` must not stop them. It still stops a notification.
Tests must still never reach the real scheduler: keep whatever holds them off it, by another way than this check if need be.

**Done when:**

1. A test with `SWARM_NOTIFY=off` and a stub scheduler unloads a loaded job, and another finds it loaded. Both fail on today's code.
2. No test of any package can reach the real `launchctl` or `systemctl`, and the PR says what holds that.
3. docs/running.md § The outside check says in one line that `SWARM_NOTIFY=off` does not reach the job, and that `--remove` is what turns it off.
