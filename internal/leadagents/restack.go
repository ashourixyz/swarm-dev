package leadagents

// restack.go is wait --lead's restack: line, from restack_lines in bin/lib/lifecycle.sh. When a
// parent PR merges, internal/restack writes `<parent> <parent PR URL> <PR URL> <head> <how> <epoch>`
// to .swarm/restack/<child> for each stacked child. A `lead` line is one no builder was told, so the
// lead must start one. The _restack-lines entry runs it (cmd/swarm/lead_agent_lines.go).

import (
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// restackSlug is the name a child's file must have: a story slug. It leaves out the .nudge.md files
// beside it, and the .tell.out files an older swarm.sh left.
var restackSlug = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]*$`)

// The words of a restack file's line and of a heads pass's PR line the rule reads.
const (
	restackLead   = "lead"   // a child no builder was told about
	restackPushed = "pushed" // a child a later pass saw on a new head
	restackPRRow  = "+"      // a LEAD_PRS line for one open story PR
	restackNudge  = ".nudge.md"
)

// RestackDeps is what RestackLines reads.
type RestackDeps struct {
	Store   iface.Store
	Dir     string // .swarm/restack
	Board   string // the board folder; a child's story is <Board>/stories/<child>.md
	LeadPRs string // LEAD_PRS: the open story PRs the last heads pass read
	PRsAt   int64  // LEAD_PRS_AT: the epoch second that pass started; 0 when none ran this run
	// Open is open_item: false for a story that is done or off the board.
	Open func(item string) bool
}

// RestackLines gives one line for each `lead` line in a child's file that has no `pushed` line for
// the same parent PR:
//
//	restack: <child> <PR URL> (parent <parent> merged), exit: start a builder in <child>'s worktree to merge the base in and push, as its Stacked line in swarm.sh status says
//
// The heads pass's LEAD_PRS gives the PR's head now, so a poll makes no gh call. A pass that lists the
// PR on a new head, and started after the lead line was written (PRsAt past its epoch), appends a
// `pushed` line to the file and gives no line: a push since the parent merged means the child is being
// worked on. A head an older pass read says nothing about a push since. A file whose story is done or
// off the board is removed, with its nudge, so a later story with its slug starts with none. Lines
// are only appended, never rewritten. A file that cannot be read gives nothing, and a failed append
// or remove says nothing, as in the bash.
func RestackLines(d RestackDeps) []string {
	files, _ := d.Store.Glob(d.Dir, "*") // the only error is a bad pattern
	prs := restackRows(d.Store, d.LeadPRs)
	var lines []string
	for _, f := range files {
		child := filepath.Base(f)
		if !d.Store.IsFile(f) || !restackSlug.MatchString(child) {
			continue
		}
		if !d.Open(d.Board + "/stories/" + child + ".md") {
			_ = d.Store.Remove(f)
			_ = d.Store.Remove(f + restackNudge)
			continue
		}
		data, err := d.Store.ReadFile(f)
		if err != nil {
			continue
		}
		lines = append(lines, restackChild(d, f, child, string(data), prs)...)
	}
	return lines
}

// restackChild is the lines of one child's file, and the pushed lines it appends to it.
func restackChild(d RestackDeps, f, child, data string, prs [][]string) []string {
	pushed := " "
	for _, l := range strings.Split(data, "\n") {
		if w := restackWords(l); len(w) >= 5 && w[4] == restackPushed { // outcome-scan: ok .swarm/restack/<child>
			pushed += w[1] + " "
		}
	}
	pushed += " "
	var lines []string
	// read skips a last line with no newline, so only the lines before the last newline count.
	rows := strings.Split(data, "\n")
	for _, l := range rows[:len(rows)-1] {
		v := restackFields(l, 6)
		p, purl, url, head, how, at := v[0], v[1], v[2], v[3], v[4], v[5] // outcome-scan: ok .swarm/restack/<child>
		if how != restackLead || strings.Contains(pushed, " "+purl+" ") {
			continue
		}
		now := restackHead(prs, url)
		if now != "" && now != head && restackPast(d.PRsAt, at) {
			_ = d.Store.AppendLine(f, p+" "+purl+" "+url+" "+now+" "+restackPushed+" "+strconv.FormatInt(d.PRsAt, 10))
			continue
		}
		lines = append(lines, "restack: "+child+" "+url+" (parent "+p+" merged), exit: start a builder in "+child+
			"'s worktree to merge the base in and push, as its Stacked line in swarm.sh status says")
	}
	return lines
}

// restackPast is `[[ "${at:-0}" =~ ^[0-9]+$ ]] && (( LEAD_PRS_AT > at ))`. at is an epoch a pass
// wrote, never with a leading zero, so it is read in base 10; one too long for a number is not past.
func restackPast(prsAt int64, at string) bool {
	if at == "" {
		at = "0"
	}
	for _, c := range at {
		if c < '0' || c > '9' {
			return false
		}
	}
	n, err := strconv.ParseInt(at, 10, 64)
	return err == nil && prsAt > n
}

// restackRows is LEAD_PRS's lines as awk splits them, none when it cannot be read.
func restackRows(store iface.Store, path string) [][]string {
	data, err := store.ReadFile(path)
	if err != nil {
		return nil
	}
	var rows [][]string
	for _, l := range strings.Split(string(data), "\n") {
		rows = append(rows, restackWords(l))
	}
	return rows
}

// restackHead is the head of the first `+` line whose PR URL is url, "" when none is.
func restackHead(rows [][]string, url string) string {
	for _, w := range rows {
		if len(w) >= 4 && w[0] == restackPRRow && w[3] == url {
			if len(w) >= 5 {
				return w[4] // outcome-scan: ok .swarm/lead/prs
			}
			return ""
		}
	}
	return ""
}

// restackBlank is awk's and read's default field separator: a space or a tab.
func restackBlank(r rune) bool { return r == ' ' || r == '\t' }

// restackWords is a line's fields as awk's default FS splits them.
func restackWords(line string) []string { return strings.FieldsFunc(line, restackBlank) }

// restackFields is `read -r v1 ... vn` over one line with the default IFS: the first n-1 words, then
// the rest of the line with its outer blanks trimmed; "" for each field the line runs out before.
func restackFields(line string, n int) []string {
	out := make([]string, n)
	rest := strings.TrimLeft(line, " \t")
	for i := 0; i < n-1; i++ {
		j := strings.IndexAny(rest, " \t")
		if j < 0 {
			out[i], rest = rest, ""
			continue
		}
		out[i], rest = rest[:j], strings.TrimLeft(rest[j:], " \t")
	}
	out[n-1] = strings.TrimRight(rest, " \t")
	return out
}
