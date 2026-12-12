// Package leadagents holds the rules of the lead's queue, the lines wait --lead, status and dash
// print for the lead, moved from bin/lib/lifecycle.sh: the lines about agents (stuck:, reported:,
// sign-blocked:, restack:, unsent brief:) and Queue, which puts every producer's lines together in
// the bash's order with its failure rule. Each file says which bash function it replaces.
//
// It is a rules package: it reads and writes files only through iface.Store and takes every other
// read (herdr, gh, git, claude, the time) as a func or a value its wiring hands in.
package leadagents
