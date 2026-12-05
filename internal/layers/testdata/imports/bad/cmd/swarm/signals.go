// The signals file's leave covers os/signal and syscall only: os/exec still fails.
package main

import (
	"os/exec"
	"os/signal"
	"syscall"
)

var _, _, _ = exec.Command, signal.Notify, syscall.SIGTERM
