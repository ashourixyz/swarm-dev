package noagent

// procs.go is bin/lib/lifecycle.sh's readers of the process list and of a step-up marker, rule for
// rule: no_agent_busy (Busy), resend_busy (ResendBusy, and its wait mode as ResendWaitBusy),
// step_up_running (StepUpRunning) and step_up_closed (StepUpClosed). cmd/swarm/no_agent.go runs Busy,
// StepUpRunning and StepUpClosed, and cmd/swarm/prompt_lines.go the resend readers.
//
// The process list is bytes the caller passes, as NO_AGENT_PS holds `ps -A -ww -o pid=,command=` (or
// the poll's command-only list for resend_busy). It is only matched: a command line may hold a token,
// so none is ever printed or put in an error. Each line is split as awk's split($0, w, " ") splits it,
// at runs of spaces, tabs and newlines, so a word never holds one.

import (
	"errors"
	"io/fs"
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/agentnames"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// The words and paths the readers compare against.
const (
	procsSwarm         = "swarm.sh"
	procsSwarmPath     = "/" + procsSwarm
	procsWaitPR        = "wait-pr"
	procsMerge         = "merge"
	procsNext          = "next"
	procsWait          = "wait"
	procsConduct       = "conduct"
	procsStepUp        = "step-up"
	procsStepUpInner   = "_step-up"
	procsBacklogFlag   = "--backlog"
	procsReviewPrefix  = "review-"
	procsConductPrefix = "conduct-"
	procsBriefsDir     = "/.swarm/briefs/"
	procsMarkerSuffix  = ".step-up"
	procsPidKey        = "pid"
	procsClosedLine    = "closed"
	procsBlanks        = " \t" // the blanks read splits a line at, IFS without its newline
)

// Procs is what the readers match against: the poll's process list, the commands that may ask an agent
// something, and how long an agent name may be. Store and ProjectDir read the step-up markers.
type Procs struct {
	Store      iface.Store
	ProjectDir string
	// PS is the process list, one process a line.
	PS []byte
	// Asks is NO_AGENT_ASKS's words: the swarm.sh commands that, while one runs for a slug, may start
	// or answer its agent. bin/lib/lifecycle.sh's line is its one copy; the caller passes it.
	Asks []string
	// NameMax is AGENT_NAME_MAX, the longest agent name.
	NameMax int
}

// procsLines is each line of the list split into words, as awk's split($0, w, " ") does.
func procsLines(ps []byte) [][]string {
	var out [][]string
	for _, line := range strings.Split(string(ps), "\n") {
		out = append(out, strings.FieldsFunc(line, func(c rune) bool { return c == ' ' || c == '\t' }))
	}
	return out
}

// procsIsSwarm is awk's w ~ /(^|\/)swarm\.sh$/: the word is swarm.sh or a path ending in /swarm.sh.
func procsIsSwarm(w string) bool {
	return w == procsSwarm || strings.HasSuffix(w, procsSwarmPath)
}

// procsHas reports whether list holds w.
func procsHas(list []string, w string) bool {
	for _, x := range list {
		if x == w {
			return true
		}
	}
	return false
}

// Busy is `no_agent_busy <slug> <name> <urls>`: true while a process runs that answers for slug though
// no agent is listed: a swarm.sh command among Asks with a later word that is slug or name (a tell
// pending), or a swarm.sh wait-pr or merge with a later word among urls.
func (p Procs) Busy(slug, name string, urls []string) bool {
	for _, w := range procsLines(p.PS) {
		for i := 0; i+1 < len(w); i++ {
			if !procsIsSwarm(w[i]) {
				continue
			}
			ask := procsHas(p.Asks, w[i+1])
			onPR := w[i+1] == procsWaitPR || w[i+1] == procsMerge
			for _, x := range w[i+2:] {
				if (ask && (x == slug || x == name)) || (onPR && procsHas(urls, x)) {
					return true
				}
			}
		}
	}
	return false
}

// ResendBusy is `resend_busy <name> [backlog]`: true while a swarm.sh command that may deliver name a
// prompt runs. That is one of Asks or conduct with a later word that, made an agent name (agentnames'
// Cut at NameMax), is name as it is, as review-<word> or as conduct-<word>; or --backlog with backlog
// set (the backlog conductor). For a conductor's name (conduct-...), any swarm.sh next or merge counts
// too, since those start conductors in their own process.
func (p Procs) ResendBusy(name string, backlog bool) bool {
	for _, w := range procsLines(p.PS) {
		for i := 0; i+1 < len(w); i++ {
			if !procsIsSwarm(w[i]) {
				continue
			}
			cmd := w[i+1]
			if strings.HasPrefix(name, procsConductPrefix) && (cmd == procsNext || cmd == procsMerge) {
				return true
			}
			if cmd != procsConduct && !procsHas(p.Asks, cmd) {
				continue
			}
			for _, x := range w[i+2:] {
				if p.procsName(x) == name || p.procsName(procsReviewPrefix+x) == name ||
					p.procsName(procsConductPrefix+x) == name || (backlog && x == procsBacklogFlag) {
					return true
				}
			}
		}
	}
	return false
}

// ResendWaitBusy is `resend_busy <name> "" wait`: true while a swarm.sh wait runs with a later word
// that, made an agent name, is name. A word that starts with a dash (a flag) or is all digits (a
// timeout) is no name.
func (p Procs) ResendWaitBusy(name string) bool {
	for _, w := range procsLines(p.PS) {
		for i := 0; i+1 < len(w); i++ {
			if !procsIsSwarm(w[i]) || w[i+1] != procsWait {
				continue
			}
			for _, x := range w[i+2:] {
				if !strings.HasPrefix(x, "-") && !procsDigits(x) && p.procsName(x) == name {
					return true
				}
			}
		}
	}
	return false
}

// procsName is resend_busy's nm(): x made an agent name, cut at NameMax.
func (p Procs) procsName(x string) string { return agentnames.Cut(x, p.NameMax) }

// procsDigits is awk's x ~ /^[0-9]+$/.
func procsDigits(x string) bool {
	if x == "" {
		return false
	}
	for i := 0; i < len(x); i++ {
		if x[i] < '0' || x[i] > '9' {
			return false
		}
	}
	return true
}

// procsMarker is slug's step-up marker, .swarm/briefs/<slug>.step-up.
func (p Procs) procsMarker(slug string) string {
	return p.ProjectDir + procsBriefsDir + slug + procsMarkerSuffix
}

// StepUpRunning is `step_up_running <slug>`: true while the process slug's .step-up marker names on its
// `pid <n>` line is in PS as a swarm.sh step-up or _step-up naming slug. A marker that is not there
// counts as running: the rung started, and start_rung removed it. One with no pid line is not running,
// unless it went since the first look; nor is one whose pid runs something else. A pid that is not in
// PS but alive now (Store.Alive) is running: a resume that rewrote the marker after the ps read. Unlike
// bash's kill -0, which would ask about the process group, Alive gives false for a pid of 0.
func (p Procs) StepUpRunning(slug string) bool {
	marker := p.procsMarker(slug)
	if _, err := p.Store.Stat(marker); err != nil {
		return true
	}
	pid := procsPid(p.Store, marker)
	if !procsDigits(pid) {
		_, err := p.Store.Stat(marker)
		return err != nil
	}
	seen := false
	for _, w := range procsLines(p.PS) {
		if len(w) == 0 || !procsSamePid(w[0], pid) {
			continue
		}
		seen = true
		for i := 1; i+1 < len(w); i++ {
			if !procsIsSwarm(w[i]) || (w[i+1] != procsStepUp && w[i+1] != procsStepUpInner) {
				continue
			}
			if procsHas(w[i+2:], slug) {
				return true
			}
		}
	}
	if seen {
		return false
	}
	n, err := strconv.Atoi(pid)
	return err == nil && p.Store.Alive(n)
}

// procsPid is the value of the marker's last `pid` line, as `while read -r k v` reads it: the first
// word, then the rest with the blanks round it cut. A last line with no newline is not read, as read
// fails on it before the loop's body runs. A marker that cannot be read gives "".
func procsPid(st iface.Store, marker string) string {
	data, err := st.ReadFile(marker)
	if err != nil {
		return ""
	}
	lines := strings.Split(string(data), "\n")
	pid := ""
	for _, line := range lines[:len(lines)-1] {
		line = strings.Trim(line, procsBlanks)
		k, v := line, ""
		if at := strings.IndexAny(line, procsBlanks); at >= 0 {
			k, v = line[:at], line[at+1:]
		}
		if k == procsPidKey {
			pid = strings.Trim(v, procsBlanks)
		}
	}
	return pid
}

// procsSamePid is awk's $1 == pid where pid is all digits: a numeric compare when $1 is all digits
// too, leading zeros aside, else a string compare.
func procsSamePid(field, pid string) bool {
	if procsDigits(field) {
		return procsTrimZeros(field) == procsTrimZeros(pid)
	}
	return field == pid
}

// procsTrimZeros is a digit string without its leading zeros, "0" for zero.
func procsTrimZeros(d string) string {
	d = strings.TrimLeft(d, "0")
	if d == "" {
		return "0"
	}
	return d
}

// StepUpClosed is `step_up_closed <slug>`: slug's .step-up marker has a line that is exactly closed,
// which the step-up writes once it got past closing the old builder. A marker that is not there or
// cannot be read has none; an error other than not there comes back beside the answer.
func (p Procs) StepUpClosed(slug string) (bool, error) {
	data, err := p.Store.ReadFile(p.procsMarker(slug))
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return false, nil
		}
		return false, err
	}
	return procsHas(strings.Split(string(data), "\n"), procsClosedLine), nil
}
