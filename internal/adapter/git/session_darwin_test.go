package git

import "syscall"

// ownSession gives the session id of the process it runs in.
func ownSession() (int, error) { return syscall.Getsid(0) }
