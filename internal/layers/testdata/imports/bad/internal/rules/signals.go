// A rules package's file named signals.go has no leave: the leave names a path, not a base name.
package rules

import (
	"os/signal"
	"syscall"
)

var _, _ = signal.Notify, syscall.SIGTERM
