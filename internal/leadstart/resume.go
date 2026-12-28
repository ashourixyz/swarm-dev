package leadstart

// resume.go is lead_sleep_exit (bin/lib/lifecycle.sh) with the resume it started (wait_lead_resume),
// rule for rule: the exit of an agent's sleep or outage stop, whose turn wait --lead resumes itself,
// once per stop. leadprompt's lines ask for it (cmd/swarm/lead_starts.go wires it).
//
// Each agent has one set of files under .swarm/lead/resume: <agent>.md, the text its tell sends;
// <agent>.out, that tell's output; <agent>.pid, `<pid> <stop> <sum>`: the tell's pid, the stop it resumes
// (the time of the agent's newest own work) and the pane read's sum (resumeSum); and <agent>.lock, held
// while a resume is started.

import (
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/leadprompt"
	"github.com/redscaresu/swarm-dev/internal/screen"
)

const (
	resumeDir      = restartLeadDir + "/resume" // LEAD_RESUME, under PROJECT_DIR
	resumeOutage   = "outage"                   // the stop kind that gets resumeOutageMsg
	resumeCheck    = "Before you repeat any step, check again the state you were acting on (the files, the branch, the PR and its checks), then carry on from where you stopped."
	resumeSleepMsg = "wait --lead: the machine this swarm runs on went to sleep mid-response, which cut your last turn off, so what it printed may be incomplete. " +
		resumeCheck
	resumeOutageMsg = "wait --lead: your last turn ended on a network error, as the machine this swarm runs on could not reach the API; it answers again now. " +
		resumeCheck
	resumeBlank = " \t" // what splits a pid file's line, as bash's read splits it
	resumeNoSum = "-"   // a sum's turn when no prompt was in the read
)

// What a resume's tell that has ended says in its output of whether the resume went: resumeSent when it
// sent or queued it (`told <agent>`, a `queued:` line the queue sends, a `replaced:` line for a newer
// tell of its kind, or the warning that herdr sent it), and resumeUnsure when it failed after herdr may
// have sent it. Any other output is a resume that did not go.
var (
	resumeSent   = regexp.MustCompile(`(?m)^(queued|replaced|warning): `)
	resumeUnsure = regexp.MustCompile(`herdr sent it the brief|herdr's reply to the brief could not be read|may or may not have the brief`)
)

// ResumeDeps is what SleepExit reads and runs through. Project is PROJECT_DIR. Start starts `swarm.sh
// tell <agent> resume <file>` detached in a session of its own, its output in out, emptied first, waits
// on nothing and gives its pid, or 0 when it did not start.
type ResumeDeps struct {
	Store   iface.Store
	Now     func() time.Time
	Start   func(agent, file, out string) int
	Project string
}

// SleepExit is lead_sleep_exit: whether s is a new stop, and the exit of its prompt: line. A stop
// already judged not new is new after all when a resume is on record for this own-work time but another
// stop: a resumed turn that hit the error again before any work of its own. A stop with no resume on
// record is resumed now (resumeStart). The line is rebuilt from the record each poll, so for the same
// stop it reads the same and wakes the lead once; once the resume's tell has ended without saying it
// sent it, the line names the tell or, when herdr may have sent it, the pane read.
func SleepExit(d ResumeDeps, s leadprompt.SleepStop) (bool, string) {
	base := d.Project + resumeDir + "/" + s.Name
	sum := resumeSum(d.Store, s.ReadFile, s.Pane)
	isNew, had := s.New, false
	if r := resumeRead(d.Store, base+".pid"); !isNew && s.LastKind == s.Kind && r.isFor(s.Stop) {
		had = resumeSame(r.sum, sum)
		isNew = !had
	}
	tell := "swarm.sh tell " + s.Name + " resume <file>"
	if had {
		switch text, ended := resumeOutput(d.Store, base); {
		case !ended || resumeSent.MatchString(text) || resumeTold(text, s.Name):
		case resumeUnsure.MatchString(text):
			return isNew, "herdr agent read " + s.Name + ", then " + tell + " only if it is still on the " + s.Kind +
				" stop, since wait --lead's resume may have reached it (" + base + ".out)"
		default:
			return isNew, tell + ", since wait --lead's resume did not go (" + base + ".out)"
		}
	}
	if had || resumeStart(d, base, s, sum) {
		return isNew, "none, wait --lead resumed it (" + tell + ")"
	}
	return isNew, tell + ", which wait --lead could not start"
}

// resumeStart is wait_lead_resume: write the text and the time to <base>.md and start the tell that
// sends it. Under <base>.lock (one mkdir, tried once), as two polls overlap while a new wait --lead takes
// over: while the last such tell still runs it starts none, and is true only when that tell was for this
// stop. One that has ended is true too, starting none, when it was for the same stop and sum: a poll that
// overlapped it read the same stop. False, starting nothing, when the lock is held, a tell for an earlier
// stop still runs, or the text cannot be written.
//
// A start that fails is true as it was in bash, where the fork had a pid to record whatever came after
// it: its record's pid, 0, runs as no process, so the next poll reads its output and says it did not go.
func resumeStart(d ResumeDeps, base string, s leadprompt.SleepStop, sum string) bool {
	if d.Store.MkdirAll(d.Project+resumeDir) != nil {
		return false
	}
	lock := base + ".lock"
	if d.Store.MakeDir(lock) != nil {
		return false
	}
	defer func() { _ = d.Store.RemoveDir(lock) }() // as bash's rmdir ... || true
	r := resumeRead(d.Store, base+".pid")
	if pidAlive(d.Store, r.pid) {
		return r.stop == s.Stop
	}
	if r.isFor(s.Stop) && resumeSame(r.sum, sum) {
		return true
	}
	msg := resumeSleepMsg
	if s.Kind == resumeOutage {
		msg = resumeOutageMsg
	}
	if d.Store.WriteFile(base+".md", []byte(msg+" ("+d.Now().UTC().Format(fixrunUTC)+")\n")) != nil {
		return false
	}
	pid := d.Start(s.Name, base+".md", base+".out")
	_ = d.Store.WriteLine(base+".pid", strconv.Itoa(pid)+" "+s.Stop+" "+sum) // as bash's echo > .pid || true
	return true
}

// resumeRecord is a pid file's line. A file with no whole line is the zero record.
type resumeRecord struct{ pid, stop, sum string }

// isFor is true for a record of a resume sent on stop.
func (r resumeRecord) isFor(stop string) bool { return pidDigits(r.pid) && r.stop == stop }

// resumeRead reads path's first line as bash's `read -r pid stop sum` does, which fails on a line with no
// newline: the first two words, then the rest less the blanks around it.
func resumeRead(st iface.Store, path string) resumeRecord {
	data, err := st.ReadFile(path)
	line, _, whole := strings.Cut(string(data), "\n")
	if err != nil || !whole {
		return resumeRecord{}
	}
	var r resumeRecord
	r.pid, line = resumeWord(line)
	r.stop, line = resumeWord(line)
	r.sum = strings.Trim(line, resumeBlank)
	return r
}

// resumeWord is s's first word and what follows it.
func resumeWord(s string) (string, string) {
	s = strings.TrimLeft(s, resumeBlank)
	if i := strings.IndexAny(s, resumeBlank); i >= 0 {
		return s[:i], s[i:]
	}
	return s, ""
}

// resumeOutput is the output of <base>'s tell, "" when it cannot be read, and whether the tell has ended.
func resumeOutput(st iface.Store, base string) (string, bool) {
	if pidAlive(st, resumeRead(st, base+".pid").pid) {
		return "", false
	}
	text, _ := st.ReadFile(base + ".out")
	return string(text), true
}

// resumeTold is true when a line of text is `told <name>`.
func resumeTold(text, name string) bool {
	return strings.Contains("\n"+text+"\n", "\ntold "+name+"\n")
}

// resumeSum is sleep_sum: the stop the pane read in file shows, as <pane>/<turn>/<line>, screen.StopID's
// checksums of the turn, from the last prompt above the stop to the stop, and of the stop's line. Neither
// the input box and footer under it, whose text changes with no new turn, nor lines that scroll off above
// that prompt count. A stop in a new pane (the agent started again) is a new one, and so is one after a
// resume, whose prompt starts a new turn and carries the resume's time. "" when the read shows no stop.
func resumeSum(st iface.Store, file, pane string) string {
	data, err := st.ReadFile(file)
	if err != nil {
		return ""
	}
	stop, ok := screen.Stop(string(data))
	if !ok {
		return ""
	}
	stop.Text = strings.TrimRight(stop.Text, "\t") // bash's read, split at tabs, cut the tabs that end it
	return pane + "/" + screen.StopID(string(data), stop)
}

// resumeSame is same_sleep: true when two sums name the same stop, as panecheck tells one stop from the
// next: the same pane, and the same turn or, with no prompt in either read (the window scrolled), the
// same stop line. True when either is empty: a sum that could not be read is no sign of a new stop.
func resumeSame(recorded, current string) bool {
	if recorded == "" || current == "" {
		return true
	}
	rpane, rturn, rline := resumeSumParts(recorded)
	cpane, cturn, cline := resumeSumParts(current)
	if rpane != cpane {
		return false
	}
	if rturn != resumeNoSum && cturn != resumeNoSum {
		return rturn == cturn
	}
	return rline == cline
}

// resumeSumParts splits a sum at its first two slashes.
func resumeSumParts(sum string) (pane, turn, line string) {
	pane, rest, _ := strings.Cut(sum, "/")
	turn, line, _ = strings.Cut(rest, "/")
	return pane, turn, line
}
