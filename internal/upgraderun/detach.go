package upgraderun

import (
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/pidlock"
)

const (
	// DetachReads is how many reads, DetachTick apart, Detach waits for its worker to hold the lock.
	DetachReads = 300
	// DetachListTenths is UPGRADE_LIST_TENTHS: how many reads, DetachTick apart, DetachList waits for
	// the worker's `will move:` line, as the worker's first reads of herdr's and Claude Code's lists
	// come before it.
	DetachListTenths = 300
	// DetachTick is the wait between two reads: bash's sleep 0.1.
	DetachTick = 100 * time.Millisecond
)

// Detach's and DetachList's lines and dies, word for word from upgrade_detach and upgrade_detach_list.
const (
	detachLine     = "swarm.sh upgrade runs detached until every agent is moved: pid %d, log %s\n"
	detachDieDir   = "upgrade: cannot make %s"
	detachDieRoot  = "upgrade: no project root to run its worker in"
	detachDieStart = "upgrade: its worker (pid %d) has not started in 30s; see %s"
	detachNotRead  = "will move: not read yet; its log names the agents once it has read herdr's list\n"
	detachWillMove = "will move:"
)

// The lines that start and end the worker's what-changed blocks (upgrade_whats_new's), as
// upgrade_detach_whats_new's awk matches them.
var (
	detachBlockStarts = []string{"What changed from ", "Lead notes on swarm-dev, "}
	detachBlockEnds   = []string{"Release pages: ", "Lead notes: "}
)

// DetachDeps is what Detach needs from its caller.
type DetachDeps struct {
	// Lock is the pid lock's: its Store makes the log's folder, and UpgradeHolder reads PidFile
	// (UPGRADE_PID) through it.
	Lock    pidlock.Deps
	PidFile string
	// Out gets the lines.
	Out io.Writer
	// Root is the project's root (PROJECT_DIR, the main checkout), the folder the worker runs in; empty
	// is a die, never the caller's folder.
	Root string
	// Start starts the run again as its detached worker (cmd/swarm's startUpgradeWorker), in folder
	// dir, its output appended to log, and gives its pid; its error is a die.
	Start func(epic, log, dir string) (int, error)
	// Size is the log's size in bytes, 0 when it is no regular file, as [[ -f ]] and wc -c give it.
	Size func(log string) int64
	// Tail is the log's bytes past byte from, as tail -c +<from+1> gives them, nil when it cannot be read.
	Tail func(log string, from int64) []byte
	// Exited says whether the worker pid has ended, and then its exit code, as kill -0 and wait do.
	Exited func(pid int) (rc int, ended bool)
	// Sleep is clock.Sleep.
	Sleep func(time.Duration)
}

// Detach is upgrade_detach: it makes the log's folder, reads the log's size, and starts the worker
// (Start) in the project's root (Root), whatever folder the caller is in: the release steps remove
// the release worktree once they have run upgrade, and a worker left in that folder has no folder
// for the shells it starts, whose reads then give no answer. Up to DetachReads times, DetachTick
// apart, it reads the holder of this project's upgrade (pidlock's UpgradeHolder): once it names the
// worker's pid, it prints the detached line and the agents the worker will move (DetachList), and
// gives 0. A worker that exits first has its lines, the log past the start's size, printed and its
// exit code given, so what is printed is the working run's. The error is a die, and its exit 1: no
// Root, a folder that cannot be made, a worker that cannot start, and one that holds no lock in 30 s.
func Detach(d DetachDeps, log, epic string) (int, error) {
	if d.Root == "" {
		return 1, errors.New(detachDieRoot)
	}
	dir := log
	if i := strings.LastIndex(log, "/"); i >= 0 { // ${1%/*}
		dir = log[:i]
	}
	if err := d.Lock.Store.MkdirAll(dir); err != nil {
		return 1, fmt.Errorf(detachDieDir, dir)
	}
	from := d.Size(log)
	pid, err := d.Start(epic, log, d.Root)
	if err != nil {
		return 1, err
	}
	held := " pid " + strconv.Itoa(pid) + ", "
	for range DetachReads {
		// A ps that failed names no holder yet: the next read asks again.
		if h, _ := pidlock.UpgradeHolder(d.Lock, d.PidFile); strings.Contains(h, held) {
			_, _ = fmt.Fprintf(d.Out, detachLine, pid, log)
			DetachList(d, log, from, pid)
			return 0, nil
		}
		if rc, ended := d.Exited(pid); ended {
			_, _ = d.Out.Write(d.Tail(log, from))
			return rc, nil
		}
		d.Sleep(DetachTick)
	}
	return 1, fmt.Errorf(detachDieStart, pid, log)
}

// DetachList is upgrade_detach_list: up to DetachListTenths reads, DetachTick apart, of the log past
// byte from, for the first `will move:` line the worker pid writes there. Once it is there, it prints
// the worker's what-changed blocks before it (detachWhatsNew), then the line. When the worker ends or
// the reads run out first, it says that the log names the agents.
func DetachList(d DetachDeps, log string, from int64, pid int) {
	for range DetachListTenths {
		lines := detachLines(d.Tail(log, from))
		for _, line := range lines {
			if strings.HasPrefix(line, detachWillMove) {
				_, _ = io.WriteString(d.Out, detachWhatsNew(lines)+line+"\n")
				return
			}
		}
		if _, ended := d.Exited(pid); ended {
			break
		}
		d.Sleep(DetachTick)
	}
	_, _ = io.WriteString(d.Out, detachNotRead)
}

// detachWhatsNew is upgrade_detach_whats_new's awk over lines: each block from a line that starts one
// to the line that ends it, each line ended by a newline, stopping at the first `will move:` line.
// It is "" when there is none.
func detachWhatsNew(lines []string) string {
	var b strings.Builder
	in := false
	for _, line := range lines {
		if strings.HasPrefix(line, detachWillMove) {
			break
		}
		in = in || detachPrefixed(line, detachBlockStarts)
		if in {
			b.WriteString(line + "\n")
		}
		in = in && !detachPrefixed(line, detachBlockEnds)
	}
	return b.String()
}

// detachPrefixed says whether line starts with one of prefixes.
func detachPrefixed(line string, prefixes []string) bool {
	for _, p := range prefixes {
		if strings.HasPrefix(line, p) {
			return true
		}
	}
	return false
}

// detachLines is b's lines as grep and awk read them: a last line with no newline counts.
func detachLines(b []byte) []string {
	s := strings.TrimSuffix(string(b), "\n")
	if s == "" {
		return nil
	}
	return strings.Split(s, "\n")
}
