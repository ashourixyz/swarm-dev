package merge

// ci_gate.py's pages reads gh's answer for a path through the poll cache when the call sets one up
// (bin/lib/ci_gate.py:46-66). This is that read, with the page rules left to the caller's accept.
// pages (reads.go) reads through it when its host is a pollHost, which CIGate makes when the call's
// environment sets the cache up. Nothing runs it yet: until the switch, ci_gate.py's copy decides.

import "github.com/redscaresu/swarm-dev/internal/iface"

// pollHost is a code host whose pages reads go through the poll cache on. Its gh calls are its
// CodeHost's.
type pollHost struct {
	iface.CodeHost
	on pollOn
}

// pageSource is where pages' reads come from: gh, which runs one gh call and gives its stdout, and the
// poll cache, off when the call's environment does not set one up (newPollOn).
type pageSource struct {
	gh func(args ...string) (string, error)
	on pollOn
}

// pagesThrough gives accept of gh api --paginate path's answer, as ci_gate.py's pages does. With
// src.on on, the read goes through pollThrough, its form gh's argv with no filter, as Python's
// through(argv, "", ...) has it, so a Go reader and a Python one share each other's entries: a kept
// read under the max age stands in for gh's, and a read accept takes is kept for the next reader.
// With src.on off, gh reads every time. gh's and accept's errors reach the caller, and nothing is
// kept then.
func pagesThrough(src pageSource, path string, accept func(string) ([]*Object, error)) ([]*Object, error) {
	argv := []string{"api", "--paginate", path}
	read := pollRead{argv: argv, fetch: func() (string, error) { return src.gh(argv...) }}
	return pollThrough(src.on, read, accept)
}
