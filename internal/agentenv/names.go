package agentenv

// The SWARM_ names the launch and restore wrappers and Claude Code's --settings env set or drop for an
// agent. The Go that starts agents names them through these constants, never as literals.
const (
	// SwarmProject is the agent's project, absolute, so its swarm.sh finds it from any folder.
	SwarmProject = "SWARM_PROJECT"
	// SwarmResume is where the plugin's hooks find a Claude agent's resume command.
	SwarmResume = "SWARM_RESUME"
	// SwarmGhLog is the file gh-shim logs the agent's gh calls in.
	SwarmGhLog = "SWARM_GH_LOG"
	// SwarmGhCaller is the name gh-shim logs those calls under: the agent's own.
	SwarmGhCaller = "SWARM_GH_CALLER"
	// SwarmGhVia is the starting command's name for its own gh calls, which the agent drops.
	SwarmGhVia = "SWARM_GH_VIA"
	// SwarmRunTimed marks a timed run, which the agent drops so its own status and next log their rows.
	SwarmRunTimed = "SWARM_RUN_TIMED"
	// SwarmAgent tells the plugin's guard hook that a Claude session is an agent's (--settings env).
	SwarmAgent = "SWARM_AGENT"
)
