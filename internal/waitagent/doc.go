// Package waitagent holds the rules of swarm.sh's wait command: its forms (Command, bash's
// wait_command and wait_body in bin/lib/lifecycle.sh) and the wait on a conductor or a review agent
// (Conductor, bash's wait_conductor in bin/lib/agents.sh).
//
// Every wait and read comes in as a func, which the wait entry fills: the package starts no
// process, reads no file and reads no time of its own.
package waitagent
