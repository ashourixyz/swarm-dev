package scarreview

import (
	"strconv"
	"strings"
	"unicode"
)

// Script is one executable file the lead keeps among its notes or in the project's .swarm/: a lock
// steward, a queue lister or a loop it wrote for itself, which a later swarm-dev may do on its own.
type Script struct {
	Path string // as the report shows it: memory/<path> or .swarm/<path>
	Job  *Job   // the known job its name or first comment names; nil for none
}

// Job is one kind of script a lead writes for a gap swarm-dev has since closed, and what closes it.
type Job struct {
	Name    string     // the job, as the report names it
	Covered string     // the swarm-dev command or change that does the job now
	words   [][]string // a script does the job when its words hold every word of one of these sets
}

// Jobs is the known jobs, one row each, in the order a script is matched against them. Each set of
// words holds two, one of them a word of swarm-dev's own (board, swarm, PR, review, test, lead), so a
// script for some other job, such as benchmark-api.sh or unlock-keychain.sh, gets no suggestion.
var Jobs = []Job{
	{Name: "lock steward", Covered: "board-lock-stale (v0.41.0): a board lock whose writer died is broken at the next take, and swarm.sh unblock stops after 3 minutes",
		words: [][]string{{"lock", "steward"}, {"board", "lock"}, {"swarm", "lock"}, {"agents", "lock"}, {"reconcile", "lock"}}},
	{Name: "whole-run loop", Covered: "drive-wire (v0.41.0): swarm.sh wait --lead runs the drive's tick on each poll, so the lead needs no loop of its own",
		words: [][]string{{"whole", "run"}, {"drive", "loop"}, {"drive", "tick"}, {"lead", "loop"}, {"swarm", "loop"}}},
	{Name: "queue lister", Covered: "swarm.sh next and swarm.sh status, with their unmerged:, queued: and stuck: lines",
		words: [][]string{{"pr", "queue"}, {"review", "queue"}, {"swarm", "queue"}, {"unmerged", "pr"}, {"stuck", "pr"}}},
	{Name: "timing script", Covered: "swarm.sh optimise, which suggests a test cap and stack_on_clash from measured waits",
		words: [][]string{{"test", "timing"}, {"time", "test"}, {"slow", "test"}, {"test", "wait"}, {"test", "cap"}}},
}

// MatchJob is the first of Jobs that a script named name, whose first comment is comment, does: one
// whose set of words all appear among the words of the two, a word also counting with an s after it.
// It gives nil when none does.
func MatchJob(name, comment string) *Job {
	have := map[string]bool{}
	for _, w := range strings.FieldsFunc(strings.ToLower(name+" "+comment), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	}) {
		have[w] = true
	}
	for i := range Jobs {
		for _, set := range Jobs[i].words {
			if allIn(set, have) {
				return &Jobs[i]
			}
		}
	}
	return nil
}

// allIn reports whether have holds every word of set, as it is or with an s after it.
func allIn(set []string, have map[string]bool) bool {
	for _, w := range set {
		if !have[w] && !have[w+"s"] {
			return false
		}
	}
	return true
}

// FirstComment is the text of the first # comment of a script, past its #! line and blank lines, its
// #s and spaces trimmed; "" when its first other line is code, or it has none.
func FirstComment(data []byte) string {
	for i, l := range splitLines(strings.ToValidUTF8(string(data), "�")) {
		l = strings.TrimSpace(l)
		if l == "" || i == 0 && strings.HasPrefix(l, "#!") {
			continue
		}
		if !strings.HasPrefix(l, "#") {
			return ""
		}
		if c := strings.TrimSpace(strings.TrimLeft(l, "#")); c != "" {
			return c
		}
	}
	return ""
}

// scriptLine is one script as the report shows it: with the command that now does its job and a
// prompt to delete it, or with no suggestion when it does no known job.
func scriptLine(s Script) string {
	head := "  script: " + s.Path
	if s.Job == nil {
		return head + ": no known job, so no suggestion"
	}
	return head + ": a " + s.Job.Name + ", a job swarm-dev now does: " + s.Job.Covered + ". Delete it once the user agrees."
}

// scriptsNote is what the report's last line says of the scripts: how many do a known job, of how
// many; "" with none, so a report with no script reads as it did before scripts were listed.
func scriptsNote(scripts []Script) string {
	if len(scripts) == 0 {
		return ""
	}
	known := 0
	for _, s := range scripts {
		if s.Job != nil {
			known++
		}
	}
	return "Scripts: " + strconv.Itoa(known) + " of " + strconv.Itoa(len(scripts)) + " do a job swarm-dev now does. "
}
