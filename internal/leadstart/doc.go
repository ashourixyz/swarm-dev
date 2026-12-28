// Package leadstart holds the runs wait --lead starts on its own, moved from bin/lib/lifecycle.sh:
// fixrun.go's fix-main runs for red base heads (main_red_fix), restart.go's restart of a review agent
// that never started (review_restart), and resume.go's resume of an agent whose turn a sleep or outage
// stop cut off (lead_sleep_exit). Each file says which bash function it replaces. wait's --lead form
// (cmd/swarm/lead_wait.go) runs FixRun, the no-agent lines (cmd/swarm/no_agent.go) run Restart, and the
// prompt: lines (cmd/swarm/lead_starts.go) SleepExit.
//
// It is a rules package: it reads and writes files only through iface.Store and takes every other
// read and act (the process list, a signal, a detached start, the time) as a func or a value its
// wiring hands in.
package leadstart
