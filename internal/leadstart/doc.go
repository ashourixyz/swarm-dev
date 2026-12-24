// Package leadstart holds the runs wait --lead starts on its own, moved from bin/lib/lifecycle.sh:
// fixrun.go's fix-main runs for red base heads (main_red_fix), and restart.go's restart of a review
// agent that never started (review_restart). Each file says which bash function it replaces. wait's
// --lead form (cmd/swarm/lead_wait.go) runs FixRun, and only its tests run that form until lw-switch;
// nothing runs Restart yet, as the no-agent lines' restart stays on _lead-starts until lw-switch.
//
// It is a rules package: it reads and writes files only through iface.Store and takes every other
// read and act (the process list, a signal, a detached start, the time) as a func or a value its
// wiring hands in.
package leadstart
