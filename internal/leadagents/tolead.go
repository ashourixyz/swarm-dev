package leadagents

// tolead.go is wait --lead's note: line: a conductor that needs the lead between its reports writes
// .swarm/inbox/to-lead-<epic>-<topic>.md, as its brief (internal/brief's ConductBrief) says, and
// the lead reads and deletes it. internal/notes' ToLead writes to-lead-<conductor>-<time>.md the same way,
// for a note no conductor will read. It has no bash form: before it, nothing read those files. The
// _lead-queue entry (cmd/swarm/lead_queue.go) runs it as the queue's last producer.

import (
	"strings"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// The folder and pattern the notes sit at, under the project, and the words of the line.
const (
	toLeadDir     = "/.swarm/inbox"
	toLeadPattern = "to-lead-*.md"
	toLeadPrefix  = "note: "
	toLeadExit    = ", exit: read it, then delete it"
	// toLeadNoText stands in for the first line of a note with no text, so the line never reads as if
	// the note were cut off.
	toLeadNoText = "(the note has no text)"
)

// ToLeadLines gives one line for each note to the lead, in the glob's order:
//
//	note: <file>: <its first non-empty line>, exit: read it, then delete it
//
// <file> is the note's full path, and its first line has the spaces at its ends cut. A note that
// cannot be read, such as one the lead deleted after the glob, gives no line. The queue gives the same
// line on every poll while the file stands, so wait --lead, which prints only a line its last poll did
// not see, prints it once, and again when its first line changes or the note comes back after a delete.
func ToLeadLines(s iface.Store, project string) []string {
	notes, _ := s.Glob(project+toLeadDir, toLeadPattern) // the only error is a bad pattern, and this one is good
	var lines []string
	for _, f := range notes {
		data, err := s.ReadFile(f)
		if err != nil {
			continue
		}
		lines = append(lines, toLeadPrefix+f+": "+toLeadFirst(string(data))+toLeadExit)
	}
	return lines
}

// toLeadFirst is the note's first line with text, its ends' spaces cut, or toLeadNoText for none.
func toLeadFirst(note string) string {
	for _, l := range strings.Split(note, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			return l
		}
	}
	return toLeadNoText
}
