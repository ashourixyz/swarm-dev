// Another file of the package that holds both leaves has neither.
package main

import (
	"os/exec"
	"os/signal"
	"syscall"
)

var _, _, _ = exec.Command, signal.Notify, syscall.SIGTERM
