package prqueue

// The lead queue's stopped: lines, rule for rule from bin/lib/lifecycle.sh's user_merges and
// stop_lines as the bash had them: which review PRs wait on the user's merge (UserMerges), and the stop
// notes of review agents that the lead hears of (StopLines). StopLines no longer hides a note whose tell
// reached a running conductor, as stop_lines did: the lead reads that conductor's pane instead
// (commands/swarm.md's stopped: arm). cmd/swarm/lead_plans.go runs them for the
// lead queue (cmd/swarm/lead_queue.go).

import (
	"path"
	"regexp"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/boardstate"
	"github.com/redscaresu/swarm-dev/internal/eventsoutcome"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// The words and paths the stop rules read and compare against.
const (
	stopsMergeAgent   = "agent"  // the merge setting under which review agents merge
	stopsStatusReady  = "ready"  // a story's status until its PR is in review
	stopsStatusReview = "review" // a story's status while its PR is reviewed
	stopsEventReview  = "review" // events.tsv's command for a review agent's verdict
	stopsEventMerge   = "merge"  // events.tsv's command for swarm.sh merge
	stopsReviewOK     = "ok"     // a review outcome that starts with it resets the merge outcome
	stopsHeld         = "held:"  // a merge outcome that starts with it was held for the user
	stopsPrefix       = "stopped: "
	stopsNoteGlob     = "*.stop.md"
	stopsNoteTail     = ".stop.md"
	stopsMD           = ".md"
	stopsReviewsDir   = "/.swarm/reviews" // under the project
	stopsStoriesDir   = "/stories/"       // under the board
	stopsColCommand   = 1                 // events.tsv's command column, awk's $2
	stopsColTarget    = 2                 // events.tsv's target column, awk's $3
	stopsKeptKey      = "kept"            // a kept story waits on its review agent or the lead
	stopsStatusKey    = "status"
	stopsNoBytes      = "\x00" // bash's $( ) drops NUL bytes
	stopsCR           = "\r"   // tr -d '\r'
	stopsNewline      = "\n"
	stopsNoteExitHead = "), exit: act on its why as "
	stopsNoteExitTail = "'s review rule says, or start a conductor for the story and send it the note with swarm.sh tell <conductor> note "
)

// stopsUserText is user_merges' awk pattern for a merge outcome that hands the PR to the user. awk's
// . matches one character, as Go's does in a UTF-8 locale; under LC_ALL=C awk's matches one byte.
var stopsUserText = regexp.MustCompile(`the user merges it|waits on the user.s merge`)

// Stops is what user_merges and stop_lines read.
// Store reads the board, .swarm/ and the poll's files. Project and Board are PROJECT_DIR and BOARD,
// each as bash holds it, and front matter is read through them as fm and get_fm read it. EventsLog is
// events.tsv and Seen is LEAD_SEEN. Merge is the merge setting (CFG_merge). Grace is the stop grace,
// in seconds, which cmd/swarm reads as bash's STOP_GRACE did, and Now the poll's time; a note's age is Now less its mtime, in whole seconds, as perl's
// time and stat give them.
// Listed says the poll read herdr's agent list (LEAD_AGENTS_OK).
// The funcs are the reads bash makes across bin/lib:
//   - NoAgentGranted is `no_agent_granted <slug>`: the story's agreed HLD grants merge;
//   - PRsHeld is prs_held, which costs_tag reads (boardstate.CostsTag);
//   - StoryConductor is `story_conductor <slug>`: the conductor a story's notes go to.
type Stops struct {
	Store     iface.Store
	Project   string
	Board     string
	EventsLog string
	Seen      string
	Merge     string
	Grace     int64
	Now       time.Time
	Listed    bool

	NoAgentGranted func(slug string) bool
	PRsHeld        boardstate.PRsHeld
	StoryConductor func(slug string) string
}

// UserMerges is `user_merges <story-file>`: true for a story whose PR waits on the user's merge. A
// kept story never does: it waits on its review agent or the lead. Otherwise it does under a merge
// setting other than agent with no HLD merge grant (NoAgentGranted), when it costs money
// (boardstate.CostsTag), or when the last merge outcome in events.tsv since its last review that
// starts with ok holds it for the user: one that starts with held:, or says the user merges it or
// waits on the user's merge. An unconfirmed merge, one to check by hand or the epic guard's goes to
// the lead, so it is not the user's. A read that fails is no value, as bash reads it: a kept: or prs:
// it cannot read is none, and an events log it cannot read holds no merge.
func (s Stops) UserMerges(story string) bool {
	slug := stopsSlug(story)
	if kept, _ := stopsValue(s.stopsReader().GetFM(story, stopsKeptKey)); kept != "" {
		return false
	}
	if s.Merge != stopsMergeAgent && !s.NoAgentGranted(slug) {
		return true
	}
	if tag, _ := boardstate.CostsTag(s.stopsReader(), story, s.PRsHeld); tag != "" {
		return true
	}
	last := ""
	for _, row := range s.stopsRows(s.EventsLog) {
		if stopsCol(row, stopsColTarget) != slug {
			continue
		}
		switch stopsCol(row, stopsColCommand) {
		case stopsEventReview:
			if strings.HasPrefix(eventsoutcome.Outcome(row), stopsReviewOK) {
				last = ""
			}
		case stopsEventMerge:
			last = eventsoutcome.Outcome(row)
		}
	}
	return strings.HasPrefix(last, stopsHeld) || stopsUserText.MatchString(last)
}

// StopLines is stop_lines: `stopped: <slug> (<note>), exit: act on its why as <conductor>'s review
// rule says, or start a conductor for the story and send it the note with swarm.sh tell <conductor>
// note <file>` for each review agent's stop note (<project>/.swarm/reviews/<slug>.stop.md, no dot
// names, in byte order as bash's glob sorts under LC_ALL=C), once it is Grace seconds old. <note> is the note's first
// line with every CR taken out, and <conductor> is StoryConductor's. The note is a regular file, its
// story's file is on the board, and that story is ready or in review: one the lead blocked or put off
// (later) waits on something else, and a done one has merged. In review, it is not one whose PR waits
// on the user's merge (UserMerges), which is not the lead's.
// The tell's marker (<slug>.stop.told beside the note) changes nothing: a note told to a running
// conductor gets the same line, so a tell after the line neither hides it nor wakes the lead again,
// as LEAD_SEEN holds whole lines.
// With no herdr list (Listed false) it gives LEAD_SEEN's stopped: lines, so a missed read neither
// drops a line nor wakes the lead with it again. A read that fails is none, as bash reads it: a note
// whose mtime cannot be read is as old as the epoch, as perl's stat gives it, and a note that cannot
// be read is empty.
func (s Stops) StopLines() []string {
	if !s.Listed {
		return s.stopsSeen()
	}
	notes, _ := s.Store.Glob(s.Project+stopsReviewsDir, stopsNoteGlob)
	var out []string
	for _, f := range notes {
		if !s.Store.IsFile(f) {
			continue
		}
		slug := strings.TrimSuffix(path.Base(f), stopsNoteTail)
		story := s.Board + stopsStoriesDir + slug + stopsMD
		if !s.Store.IsFile(story) {
			continue
		}
		status, _ := stopsValue(s.stopsReader().FM(story, stopsStatusKey))
		if status != stopsStatusReady && (status != stopsStatusReview || s.UserMerges(story)) {
			continue
		}
		if s.stopsAge(f) < s.Grace {
			continue
		}
		cond := s.StoryConductor(slug)
		out = append(out, stopsPrefix+slug+" ("+s.stopsNote(f)+stopsNoteExitHead+cond+stopsNoteExitTail+f)
	}
	return out
}

// stopsAge is `perl -e 'print time - (stat shift)[9]' <f>`: Now less f's mtime, in whole seconds. A
// stat that fails gives no mtime, which perl reads as 0.
func (s Stops) stopsAge(f string) int64 {
	var mtime int64
	if fi, err := s.Store.Stat(f); err == nil {
		mtime = fi.ModTime().Unix()
	}
	return s.Now.Unix() - mtime
}

// stopsNote is `$(head -1 <f> | tr -d '\r')`: f's first line, every CR and NUL taken out, or "" when
// f cannot be read.
func (s Stops) stopsNote(f string) string {
	b, err := s.Store.ReadFile(f)
	if err != nil {
		return ""
	}
	line, _, _ := strings.Cut(string(b), stopsNewline)
	return strings.NewReplacer(stopsCR, "", stopsNoBytes, "").Replace(line)
}

// stopsSeen is `grep '^stopped: ' <LEAD_SEEN>`: its lines that start with stopped:, none when it
// cannot be read.
func (s Stops) stopsSeen() []string {
	b, err := s.Store.ReadFile(s.Seen)
	if err != nil {
		return nil
	}
	var out []string
	for _, line := range prsLines(string(b)) {
		if strings.HasPrefix(line, stopsPrefix) {
			out = append(out, line)
		}
	}
	return out
}

// stopsRows is the events log at p as awk -F'\t' reads it: one row a line, a last line with no
// newline included, each split at every tab. A log that cannot be read has no rows.
func (s Stops) stopsRows(p string) [][]string {
	b, err := s.Store.ReadFile(p)
	if err != nil {
		return nil
	}
	var rows [][]string
	for _, line := range prsLines(string(b)) {
		rows = append(rows, strings.Split(line, "\t"))
	}
	return rows
}

// stopsCol is awk's $(i+1): the row's column i, or "" past its end.
func stopsCol(row []string, i int) string {
	if i < len(row) {
		return row[i]
	}
	return ""
}

// stopsReader is the front-matter reader over s's board and project.
func (s Stops) stopsReader() frontmatter.Reader {
	return frontmatter.Reader{Store: s.Store, Board: s.Board, ProjectDir: s.Project}
}

// stopsValue is a front-matter read as $( ) hands it to bash: its output with every trailing newline
// cut.
func stopsValue(out []byte, _ bool, err error) (string, error) {
	return strings.TrimRight(string(out), stopsNewline), err
}

// stopsSlug is `basename <story> .md`: the file's name, its folder and trailing slashes cut, without
// .md unless .md is the whole name.
func stopsSlug(story string) string {
	name := path.Base(story)
	if name != stopsMD {
		name = strings.TrimSuffix(name, stopsMD)
	}
	return name
}
