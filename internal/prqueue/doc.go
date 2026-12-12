// Package prqueue holds the rules of the lead queue's PR lines as they move to Go, from
// bin/lib/lifecycle.sh's lead queue: every file of it is those lines' rules. heads.go is the heads
// pass's reads: a PR's head (PRHead), whether a PR's heads are green (HeadsGreen) and the heads of the
// PRs a protected hold names (HeldHeads).
//
// Several stories add files to this package at once, so each file's unexported package-level names
// start with its file's stem (heads.go's with heads), and two files never declare the same name.
package prqueue
