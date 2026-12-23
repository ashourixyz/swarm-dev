// Package leadstart holds the runs wait --lead starts on its own, moved from bin/lib/lifecycle.sh:
// fixrun.go's fix-main runs for red base heads (main_red_fix), and restart.go's restart of a review
// agent that never started (review_restart). Each file says which bash function it replaces. Nothing
// runs them yet: lw-wire hands them their reads and starts.
//
// It is a rules package: it reads and writes files only through iface.Store and takes every other
// read and act (the process list, a signal, a detached start, the time) as a func or a value its
// wiring hands in.
package leadstart
