package main

// upgradeStartNohup is the sh program the worker's session start runs bash through: it ignores HUP, as
// nohup does, and QUIT, as bash starts every & job, then execs the run in its own process, which keeps
// sh's pid. It leaves INT as the start gives it, at its default (workerStartSignals), where bridgeNohup
// ignores it too: sh cannot reset an INT it was started with ignored, so that comes before sh starts.
const upgradeStartNohup = `trap '' HUP QUIT; exec "$@"`

// upgradeStartWorker is the variable that makes the run upgrade's worker, which main logs as the run's
// one event and which holds the project's upgrade (bin/lib/lifecycle.sh's upgrade_agents).
const upgradeStartWorker = "SWARM_UPGRADE_WORKER=1"

// startUpgradeWorker starts `bash <home>/bin/swarm.sh upgrade [<epic>]` as upgrade's detached worker,
// as upgrade_detach's `nohup python3 ... &` start does (bin/lib/lifecycle.sh): with SWARM_UPGRADE_WORKER=1,
// in a session of its own, stdin on /dev/null, both streams appended to log, and HUP and QUIT ignored
// with INT at its default, whatever this process ignores. An empty epic is left out, as ${2:+"$2"} does.
// It runs in folder dir, upgraderun's Root, the project's root, where the python3 start left it in this
// process's folder, which the release steps remove once they have run upgrade. It gives the run's
// pid, which is its session's id too, or bridgeStart's error, and then nothing runs. Nothing runs it
// yet: upg-wire passes it to upgrade's detach.
func (c *call) startUpgradeWorker(epic, log, dir string) (int, error) {
	args := []string{}
	if epic != "" {
		args = append(args, epic)
	}
	var pid int
	var err error
	workerStartSignals(func() {
		pid, err = c.bridgeWith(bridgeVars{set: []string{upgradeStartWorker}}).
			bridgeStart(bridgeDetach{out: log, session: true, nohup: upgradeStartNohup, dir: dir},
				"upgrade", args...)
	})
	return pid, err
}
