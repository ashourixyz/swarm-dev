package herdr

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// chunkSize is how many bytes ReadLine asks the socket for at a time, as herdr_events.py's recv does.
const chunkSize = 65536

// errNewlineInLine is Send's error for a line that would reach herdr as two.
var errNewlineInLine = errors.New("a line to send holds a newline")

// stream is one connection to herdr's socket, read a line at a time. buf holds what was read past the
// last line given, a part line cut off by a deadline included.
type stream struct {
	conn net.Conn
	buf  []byte
}

var _ iface.EventStream = (*stream)(nil)

// Events dials herdr's unix socket at socket, giving up at deadline. The error is for a socket that
// could not be reached by then.
func (Runner) Events(socket string, deadline time.Time) (iface.EventStream, error) {
	dialer := net.Dialer{Deadline: deadline}
	conn, err := dialer.Dial("unix", socket)
	if err != nil {
		return nil, err
	}
	return &stream{conn: conn}, nil
}

// Send writes line and a newline, giving up at deadline. A line holding a newline is refused.
func (s *stream) Send(line []byte, deadline time.Time) error {
	if bytes.IndexByte(line, '\n') >= 0 {
		return errNewlineInLine
	}
	if err := s.conn.SetWriteDeadline(deadline); err != nil {
		return err
	}
	_, err := s.conn.Write(append(append([]byte{}, line...), '\n'))
	return err
}

// ReadLine gives the next line herdr sent, without its newline, giving up at deadline however slowly
// herdr sends it. Part of a line read before the deadline stays in buf for the next call. Past the
// deadline the error wraps os.ErrDeadlineExceeded; once herdr closes the connection it wraps io.EOF.
func (s *stream) ReadLine(deadline time.Time) ([]byte, error) {
	chunk := make([]byte, chunkSize)
	for {
		if i := bytes.IndexByte(s.buf, '\n'); i >= 0 {
			line := append([]byte{}, s.buf[:i]...)
			s.buf = s.buf[i+1:]
			return line, nil
		}
		if err := s.conn.SetReadDeadline(deadline); err != nil {
			return nil, err
		}
		n, err := s.conn.Read(chunk)
		s.buf = append(s.buf, chunk[:n]...)
		if n > 0 {
			continue
		}
		if errors.Is(err, io.EOF) {
			return nil, fmt.Errorf("herdr closed the connection: %w", err)
		}
		if err != nil {
			return nil, err
		}
	}
}

// Close closes the connection.
func (s *stream) Close() error {
	return s.conn.Close()
}
