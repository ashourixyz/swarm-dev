// Command swarm's signals.go is the one file outside the adapters that may import os/signal and syscall.
package main

import (
	"os/signal"
	"syscall"
)

var _, _ = signal.Notify, syscall.SIGTERM
