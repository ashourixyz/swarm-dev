package drive

// stepup.go is the rule for a step-up that closed its builder and then failed to start the next one:
// which stories events.tsv shows waiting on swarm.sh step-up --resume, since when, and how often the
// drive has resumed each. swarm.sh stalls lists such a story only when its .swarm/briefs/<slug>.step-up
// marker is there and no builder of it runs; the drive acts on that line.

import (
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/eventsoutcome"
)

// MaxResumes is how many times the drive resumes one failed step-up before it leaves it to the lead.
const MaxResumes = 3

// The events.tsv words a step-up's lines use. step-up and step-up:resume are the commands' own lines,
// _step-up the ladder's, step-up:failed the line a step-up logs once it closed the builder and could
// not start the next (bin/lib/lifecycle.sh's step_up_die and step_up_failed), and escalate the line a
// build or a rung logs once it starts.
const (
	stepUpCmd       = "step-up"
	stepUpResumeCmd = "step-up:resume"
	stepUpLadderCmd = "_step-up"
	stepUpFailedCmd = "step-up:failed"
	escalateCmd     = "escalate"
	eventOK         = "ok"
	eventOKDetail   = "ok ("
	eventTimeLayout = "2006-01-02T15:04:05Z"
	eventOnField    = "on"
	eventStarted    = "started"
	eventDrive      = "drive"
	markerPidWord   = "pid"
)

// StepUpLog is what events.tsv says of one story's step-ups: whether its last step-up line is a
// failure (Failed), when the run of failures that ends with it began (Since) and when its last failure
// came (Last), and how many resumes the drive started since the run began (Tries: its `drive step-up
// started on=<slug>` lines, logged before each resume runs, so a tick killed in one still counts it).
type StepUpLog struct {
	Failed      bool
	Since, Last time.Time
	Tries       int
}

// StepUpLogs reads each story's StepUpLog from events.tsv's rows, each split at its tabs, in file
// order. A step-up:failed line starts a run of failures, or carries one on. An ok step-up,
// step-up:resume, _step-up or escalate line (a step-up that ended well, or a build or a rung that
// started) ends it and clears the tries. One of those that is not ok changes nothing: a resume that
// failed past its marker logs its own step-up:failed line, and one refused before it changed nothing.
// A row too short to have a target, or whose time does not parse, is skipped.
func StepUpLogs(rows [][]string) map[string]StepUpLog {
	out := map[string]StepUpLog{}
	for _, row := range rows {
		if len(row) < 3 {
			continue
		}
		at, err := time.Parse(eventTimeLayout, row[0])
		if err != nil {
			continue
		}
		cmd, target, outcome := row[1], row[2], eventsoutcome.Outcome(row)
		ok := outcome == eventOK || strings.HasPrefix(outcome, eventOKDetail)
		switch {
		case cmd == eventDrive && target == string(KindStepUp) && outcome == eventStarted:
			slug := eventsoutcome.Fields(row)[eventOnField]
			if l := out[slug]; l.Failed {
				l.Tries++
				out[slug] = l
			}
		case cmd == stepUpFailedCmd:
			l := out[target]
			if !l.Failed {
				l = StepUpLog{Failed: true, Since: at}
			}
			l.Last = at
			out[target] = l
		case ok && (cmd == stepUpCmd || cmd == stepUpResumeCmd || cmd == stepUpLadderCmd || cmd == escalateCmd):
			delete(out, target)
		}
	}
	return out
}

// MarkerPid is the pid on a .step-up marker's `pid <n>` line (bin/lib/lifecycle.sh's step_up_marker),
// the swarm.sh that wrote it, and 0 when it has none: while that process runs, the step-up is under
// way and nothing resumes it.
func MarkerPid(text string) int {
	for _, line := range strings.Split(text, "\n") {
		if word, n, ok := strings.Cut(line, " "); ok && word == markerPidWord {
			if pid, err := strconv.Atoi(n); err == nil && pid > 0 {
				return pid
			}
		}
	}
	return 0
}

// Running reports whether a step-up of the story runs now, from its marker: the pid on its pid line is
// alive (alive) and the marker was written (written) no earlier than the last failure, as each step-up
// and each resume writes it again as it begins. A marker written before that failure is the failed
// step-up's own, and a live process on its pid is another that took the pid since.
func (l StepUpLog) Running(alive bool, written time.Time) bool {
	return alive && !written.Truncate(time.Second).Before(l.Last)
}

// resumeNeed is the need line for a failed step-up the drive resumed MaxResumes times.
func resumeNeed(slug string) string {
	return "step-up: " + slug + "'s step-up failed to start, and the drive's " + strconv.Itoa(MaxResumes) +
		" resumes did not start it, exit: swarm.sh step-up --resume " + slug + " once the cause is fixed"
}

// resumes are the step-up resumes for the stalls lines whose exit is swarm.sh step-up --resume <slug>,
// and their need lines. One story is resumed a tick, the first in the lines' order with tries left; a
// story with MaxResumes tries (tries, by slug) gets a need line in its place. A kind: lead story is
// left alone. While load is over max_load nothing is resumed, as a resume starts a builder, and a need
// line says so for each.
func resumes(stalls []string, tries map[string]int, lead map[string]bool, overLoad bool) ([]Action, []string) {
	var acts []Action
	var needs, seen []string
	for _, line := range stalls {
		m := stepUpLine.FindStringSubmatch(line)
		if m == nil || m[1] != m[2] || lead[m[1]] || slices.Contains(seen, m[1]) {
			continue
		}
		seen = append(seen, m[1])
		switch {
		case tries[m[1]] >= MaxResumes:
			needs = append(needs, resumeNeed(m[1]))
		case overLoad:
			needs = append(needs, "load: over max_load, so "+m[1]+"'s failed step-up is not resumed")
		case len(acts) == 0:
			acts = append(acts, Action{Kind: KindStepUp, Target: m[1]})
		}
	}
	return acts, needs
}
