package next

// step_cache.go is _step's shared answer. Every caller of swarm.sh _step (the lead's stop hook, /epic
// and /hld) used to work next's step out on its own, and dozens of them could run at once on one
// board. StepCache keeps the answer under .swarm/ for StepCacheTTL, keyed on what the board looks
// like, so a caller in that window reads it, and a caller that finds a run already working waits for
// that run's answer instead of starting its own.

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"strconv"
	"time"

	"github.com/redscaresu/swarm-dev/internal/boardlock"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

const (
	// StepCacheTTL is how long a kept answer is reused once its run ended: a few seconds, so a story
	// that changes while no file of the key does (herdr's agents, a gh cache) is seen soon.
	StepCacheTTL = 3 * time.Second
	// StepCacheWait is the longest a caller waits for another caller's run. Past it, the caller works
	// the step out itself, as a caller did before the cache.
	StepCacheWait = 120 * time.Second
	// StepCacheCommand is what the lock's holder file names as the holder's command.
	StepCacheCommand = "_step"
)

// Under the project: the folder the cache lives in, the kept answer, the lock a working run holds,
// and the files beside the board that change next's step (events.tsv, the board state, next-seen).
const (
	stepCacheSwarm      = "/.swarm"
	stepCacheFile       = stepCacheSwarm + "/step-cache"
	stepCacheLock       = stepCacheSwarm + "/step-cache.lock"
	stepCacheEvents     = stepCacheSwarm + "/events.tsv"
	stepCacheBoardState = stepCacheSwarm + "/board-state"
	stepCacheSeen       = stepCacheSwarm + "/lead/next-seen"
	stepCacheBoardFiles = ".md"
	stepCacheAllFiles   = ""
	stepCacheMissing    = "-"
)

// StepCache is one project's shared _step answer.
type StepCache struct {
	Store iface.Store
	Now   func() time.Time
	Sleep func(time.Duration)
	// Pid is the process that runs the step, which the lock's holder file names, so a lock its
	// holder left when it was killed is broken by the next caller.
	Pid int
	// Project and Board are the project's folder and its board's.
	Project, Board string
	// Env is the caller's settings that change the answer, such as HERDR_ENV and PATH, each as
	// name=value. Two callers with different ones never share an answer.
	Env []string
	// Broke is told of a lock a killed holder left, which Step broke and took.
	Broke func(dir string, pid int, command string)
}

// StepWork works the step out: what it printed on stdout, and its exit code.
type StepWork func() ([]byte, int)

// Step gives next's step and its exit code, from the kept answer when one is fresh, else from work.
//
//   - With no .swarm/ folder in the project there is nowhere to keep an answer: it runs work.
//   - A kept answer is fresh while its key is the key now (stepCacheKey) and it ended under
//     StepCacheTTL ago.
//   - Otherwise it takes the lock .swarm/step-cache.lock (internal/boardlock), waiting up to
//     StepCacheWait while another caller's run holds it. Once it holds the lock it works the key out
//     again, as the board may have moved while it waited, and gives the answer that run kept when it
//     is fresh. Otherwise it runs work, keeps its stdout when it exited 0, and lets go of the lock.
//   - A lock that cannot be taken, or is still held once the wait is over, does not stop the step:
//     work runs without it.
//
// Keeping the answer is best effort: a write that fails keeps nothing, and the step still gives
// work's answer.
func (s StepCache) Step(work StepWork) ([]byte, int) {
	if info, err := s.Store.Stat(s.Project + stepCacheSwarm); err != nil || !info.IsDir() {
		return work()
	}
	key := s.stepCacheKey()
	if out, ok := s.stepCacheFresh(key); ok {
		return out, 0
	}
	lock := s.Project + stepCacheLock
	d := boardlock.Deps{Store: s.Store, Now: s.Now, Sleep: s.Sleep, Pid: s.Pid, Command: StepCacheCommand, Self: s.Pid, Broke: s.Broke}
	if boardlock.Take(d, lock, StepCacheWait) == nil {
		defer func() { _ = boardlock.Release(s.Store, lock, s.Pid) }()
		key = s.stepCacheKey()
		if out, ok := s.stepCacheFresh(key); ok {
			return out, 0
		}
	}
	out, code := work()
	if code == 0 {
		s.stepCacheKeep(key, out)
	}
	return out, code
}

// stepCacheKey is the board as next's step reads it, hashed: Env, then each story, epic, HLD and
// other .md file under the board, each file of the board state, events.tsv and next-seen, each named
// with its modification time to the nanosecond and its size. A file written, added or removed changes
// it. A folder that cannot be listed, or a file that is not there, is named with "-".
func (s StepCache) stepCacheKey() string {
	var b bytes.Buffer
	for _, e := range s.Env {
		b.WriteString("env " + e + "\n")
	}
	s.stepCacheTree(&b, s.Board, stepCacheBoardFiles)
	s.stepCacheTree(&b, s.Project+stepCacheBoardState, stepCacheAllFiles)
	s.stepCacheStamp(&b, s.Project+stepCacheEvents)
	s.stepCacheStamp(&b, s.Project+stepCacheSeen)
	sum := sha256.Sum256(b.Bytes())
	return hex.EncodeToString(sum[:])
}

// stepCacheTree adds a line for dir, then stepCacheStamp's line for each file under it whose name ends
// in suffix, in sorted order.
func (s StepCache) stepCacheTree(b *bytes.Buffer, dir, suffix string) {
	files, err := s.Store.WalkFiles(dir, suffix)
	if err != nil {
		b.WriteString("dir " + dir + " " + stepCacheMissing + "\n")
		return
	}
	b.WriteString("dir " + dir + "\n")
	paths := make([]string, 0, len(files))
	for p := range files {
		paths = append(paths, p)
	}
	slices.Sort(paths)
	for _, p := range paths {
		s.stepCacheStamp(b, p)
	}
}

// stepCacheStamp adds path's line to b: its name, modification time in nanoseconds and size, or "-"
// for a path that cannot be stated.
func (s StepCache) stepCacheStamp(b *bytes.Buffer, path string) {
	info, err := s.Store.Stat(path)
	if err != nil {
		b.WriteString("file " + path + " " + stepCacheMissing + "\n")
		return
	}
	b.WriteString("file " + path + " " + strconv.FormatInt(info.ModTime().UnixNano(), 10) + " " + strconv.FormatInt(info.Size(), 10) + "\n")
}

// stepCacheFresh gives the kept answer and true when the cache file holds key and its run ended under
// StepCacheTTL ago, and not in the future. The file is three parts: the key on its first line, the
// time the run ended (Unix nanoseconds) on its second, and the answer after them, as stepCacheKeep
// writes it.
func (s StepCache) stepCacheFresh(key string) ([]byte, bool) {
	data, err := s.Store.ReadFile(s.Project + stepCacheFile)
	if err != nil {
		return nil, false
	}
	kept, rest, ok := bytes.Cut(data, []byte("\n"))
	if !ok || string(kept) != key {
		return nil, false
	}
	at, out, ok := bytes.Cut(rest, []byte("\n"))
	if !ok {
		return nil, false
	}
	ns, err := strconv.ParseInt(string(at), 10, 64)
	if err != nil {
		return nil, false
	}
	age := s.Now().Sub(time.Unix(0, ns))
	if age < 0 || age >= StepCacheTTL {
		return nil, false
	}
	return out, true
}

// stepCacheKeep writes key, the time now and out to the cache file through a temp file renamed over
// it, so a reader never sees half an answer. Its time is when the run ended: an answer from a slow run
// is still shared for the whole window. A failed write keeps nothing.
func (s StepCache) stepCacheKeep(key string, out []byte) {
	data := []byte(key + "\n" + strconv.FormatInt(s.Now().UnixNano(), 10) + "\n")
	_ = s.Store.WriteAtomic(s.Project+stepCacheFile, append(data, out...))
}
