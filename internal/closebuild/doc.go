// Package closebuild holds the rules swarm.sh close follows to decide what a close of a builder
// does to its story's build: whether the close ends a failed build (failed_build), and why
// `close <name> impossible` cannot hand a story on (impossible_refused). Both read only: nothing here
// writes, closes or deletes. swarm.sh close runs them (cmd/swarm/close_build.go).
package closebuild
