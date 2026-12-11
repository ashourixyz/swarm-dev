// Package next holds the rules of swarm.sh next as they move to Go, from bin/lib/board.sh's next_step
// to dep_holds and bin/lib/merge.sh's board_ready to conduct_stop. Every file of it is next's:
// front.go and lead.go are the lines next prints before its step, step_cache.go is _step's shared
// answer, and ready.go is which stories next can build and which epics it can plan.
package next
