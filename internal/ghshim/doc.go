// Package ghshim holds the rules of bin/gh-shim/gh, the gh that internal/ghenv puts first on a
// run's PATH and every agent's: which gh on PATH is the real one, when the shim refuses to run, the line it
// logs for each call and the trim that keeps that log small. It starts no process and reads no
// variable: the caller passes each variable's value.
package ghshim
