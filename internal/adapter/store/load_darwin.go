package store

import "syscall"

// The module's one per-OS source file. It declares no name, so no source scan reads two files as one
// package declaring a name twice (atime.go).
func init() { loadSysctl = func() (string, error) { return syscall.Sysctl("vm.loadavg") } }
