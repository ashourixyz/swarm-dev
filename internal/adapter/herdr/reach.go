package herdr

import (
	"net"
	"time"
)

// Reach dials addr (host:port) over TCP, its DNS lookup included, giving up once bound passes, and
// closes the connection at once: whether the agents' API answers, after a pane showed a network error
// stop. It sends nothing. The error is for an address that could not be reached by then.
func (Runner) Reach(addr string, bound time.Duration) error {
	conn, err := net.DialTimeout("tcp", addr, bound)
	if err != nil {
		return err
	}
	return conn.Close()
}
