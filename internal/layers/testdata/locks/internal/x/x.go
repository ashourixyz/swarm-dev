// Package x takes a lock in each way locks_test.go's scan finds, beside look-alikes it must pass over.
// os.Mkdir("in a comment", 0o755) is one of those.
package x

import (
	"os"
	stdos "os"
	"sync"
	"syscall"
)

var top = os.Mkdir("top", 0o755)

const flags = os.O_CREATE | os.O_EXCL

// Take makes a folder and a link. Its calls are take sites.
func Take(p string) error {
	_ = os.MkdirAll(p, 0o755)
	_ = stdos.Mkdir(
		p+".d",
		0o755)
	return os.Link("tmp", p+".pid")
}

// Exclusive opens files that must not be there.
func Exclusive(path, other string) {
	_, _ = os.OpenFile(path, os.O_CREATE|os.O_EXCL, 0o600)
	_, _ = os.OpenFile(path, os.O_EXCL, 0)
	_, _ = syscall.Open(other, syscall.O_EXCL, 0)
	_, _ = os.OpenFile(path, os.O_CREATE, 0o600)
}

// held locks a file, then lets it go.
func held(f *os.File) {
	_ = syscall.Flock(int(f.Fd()), syscall.LOCK_EX)
	_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
}

// Taker declares Take, which is no call.
type Taker interface {
	Take(p string) error
}

type maker struct{}

func (maker) Mkdir(string, int) {}

func use(t Taker, dir string) {
	var mu sync.Mutex
	mu.Lock()
	defer mu.Unlock()
	_ = Take(dir)
	_ = t.Take("again")
	Exclusive(
		"a",
		"b",
	)
	maker{}.Mkdir("a method", 0)
	_ = `os.Mkdir("in a string", 0o755)`
	_ = Take
}
