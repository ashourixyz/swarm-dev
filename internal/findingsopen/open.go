// Package findingsopen holds the rules of bash's out_of_scope_findings, which was in bin/lib/reports.sh:
// the findings the swarm declined as out of scope or deferred, and has not picked up since. next's
// idle lines offer them through the binary's _out-of-scope-findings entry, and swarm.sh retro lists
// them from its window's day.
package findingsopen

import (
	"bytes"
	"errors"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// IdleFindingDays is how many days back Open looks when it is given no day, as bash's
// IDLE_FINDING_DAYS was.
const IdleFindingDays = 30

// GitSeconds bounds each git run Open makes. bash's git runs had no bound.
const GitSeconds = 30

// findings.tsv's columns that Open reads, by index: a row's day, kind, PR, text, outcome and reason.
const (
	colDay = iota
	colKind
	colPR
	colText
	colOutcome
	colReason = colOutcome + 2
)

// declined is the outcome column's value on a row the builder declined.
const declined = "declined"

// The reasons of a decline Open lists: the swarm's own follow-ups.
const (
	reasonOutOfScope = "out-of-scope"
	reasonDeferred   = "deferred"
)

// The layout of the day Open is given, and of the day it works out for itself.
const dayLayout = "2006-01-02"

// storiesGlob is the board's story files, as bash's "${BOARD}"/stories/*.md.
const storiesGlob = "stories/*.md"

// storiesDir is the board's folder of stories, which git log is limited to.
const storiesDir = "stories"

// readVars is how many names bash's `read -r text day reason line` fills.
const readVars = 4

// Open is out_of_scope_findings over findings (findings.tsv's path) and board (the board's folder):
// the rows declined as out-of-scope or deferred on since or later, newest first, one string each,
// with no newline:
//
//	<reason> TAB <day> <kind> <pr>: <text>
//
// Rows split at each tab, as awk -F'\t' splits them, so a short row's missing fields are empty. Each
// text counts only by its newest row, so a later fixed row drops an earlier decline. A row is then
// dropped when a story file on the board holds its text, or when the board is in a git repo and a
// commit on any branch since the row's day 00:00 added or removed the text under stories/.
//
// The text, day and reason are split out of the kept row's line as bash's `IFS=$'\t' read` split it,
// where tabs in a row count as one: so a row with an empty text reads its day as the text and its
// reason as the day, and prints its line as the reason with an empty line after the tab.
//
// With since empty, the day is IdleFindingDays before today's local date on the real clock, as
// bash's date -v-30d, which no test pin of the clock reaches. A since that is not YYYY-MM-DD is an error, with
// bash's text. A findings file that cannot be read lists nothing, as bash's awk did. A git that fails
// or is cut keeps its row: the stories' history is one git log since the oldest row's day, so a failed
// one keeps every row.
func Open(store iface.Store, repo iface.Repo, findings, board, since string) ([]string, error) {
	if since == "" {
		since = DefaultSince(clock.Real())
	} else if !isDay(since) {
		return nil, errors.New("out_of_scope_findings: not a YYYY-MM-DD day: " + since)
	}
	data, err := store.ReadFile(findings)
	if err != nil {
		return nil, nil
	}
	b := &openBoard{store: store, repo: repo, dir: board}
	var rows [][readVars]string
	for _, row := range openRows(string(data), since) {
		v := readTabs(row)
		rows = append(rows, v)
		if day := v[1]; isDay(day) {
			b.texts = append(b.texts, v[0])
			if b.oldest == "" || day < b.oldest {
				b.oldest = day
			}
		}
	}
	var out []string
	for _, v := range rows {
		text, day, reason, line := v[0], v[1], v[2], v[3]
		if b.storyHolds(text) || b.commitFor(text, day) == commitFound {
			continue
		}
		out = append(out, reason+"\t"+line)
	}
	return out, nil
}

// DefaultSince is the day Open counts from when it is given none: IdleFindingDays before now's
// local date, as YYYY-MM-DD.
func DefaultSince(now time.Time) string {
	return now.AddDate(0, 0, -IdleFindingDays).Format(dayLayout)
}

// isDay reports whether s is four digits, a dash, two digits, a dash and two digits, as bash's
// ^[0-9]{4}-[0-9]{2}-[0-9]{2}$ matches it.
func isDay(s string) bool {
	if len(s) != len(dayLayout) {
		return false
	}
	for i := 0; i < len(s); i++ {
		if dayLayout[i] == '-' {
			if s[i] != '-' {
				return false
			}
		} else if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// openRows is the awk program's output over data, findings.tsv's text, one string per kept row,
// newest first: the row's text, day, reason and `<day> <kind> <pr>: <text>`, tab-separated. A row is
// kept when it is a decline with reason out-of-scope or deferred, its day is since or later (a byte
// compare, as awk compares two strings), and no later row has its text. Every line counts as a row
// for that last check, a blank one too, as each is an awk record.
func openRows(data, since string) []string {
	if data == "" {
		return nil
	}
	records := strings.Split(strings.TrimSuffix(data, "\n"), "\n")
	rows := make([][]string, len(records))
	last := make(map[string]int, len(records))
	for i, r := range records {
		rows[i] = strings.Split(r, "\t")
		last[openField(rows[i], colText)] = i
	}
	var out []string
	for i := len(rows) - 1; i >= 0; i-- {
		f := rows[i]
		day, text, reason := openField(f, colDay), openField(f, colText), openField(f, colReason)
		if openField(f, colOutcome) != declined || (reason != reasonOutOfScope && reason != reasonDeferred) ||
			day < since || last[text] != i {
			continue
		}
		line := day + " " + openField(f, colKind) + " " + openField(f, colPR) + ": " + text
		out = append(out, text+"\t"+day+"\t"+reason+"\t"+line)
	}
	return out
}

// openField is field i of a row, or empty past its end, as awk's $<i+1>.
func openField(f []string, i int) string {
	if i < len(f) {
		return f[i]
	}
	return ""
}

// readTabs splits s as bash's `IFS=$'\t' read -r a b c d` does: a tab is IFS whitespace, so leading
// and trailing tabs are dropped and a run of tabs is one break. The last name takes the rest.
func readTabs(s string) [readVars]string {
	var v [readVars]string
	s = strings.TrimLeft(s, "\t")
	for i := 0; i < readVars-1 && s != ""; i++ {
		field, rest, _ := strings.Cut(s, "\t")
		v[i] = field
		s = strings.TrimLeft(rest, "\t")
	}
	v[readVars-1] = strings.TrimRight(s, "\t")
	return v
}

// commitState is what Open's git read of one text gave.
type commitState int

// What the git read gave.
const (
	commitAbsent commitState = iota // no commit, or the board is in no git repo
	commitFound                     // a commit since the day added or removed the text
	commitFailed                    // git could not start, failed or was cut
)

// openBoard is the board Open checks each row against. It reads the story files, asks git whether
// the board is in a repo, and reads the stories' history since the oldest row's day, once each, at the
// first row that needs them.
type openBoard struct {
	store  iface.Store
	repo   iface.Repo
	dir    string
	oldest string // the oldest YYYY-MM-DD day among the rows, which the one history read starts from

	stories  [][]byte // each story file's bytes, once read
	read     bool     // stories has been read
	gitAsked bool     // inGit has been asked
	inGit    bool     // the board is in a git repo

	texts     []string                  // the texts of the rows with a YYYY-MM-DD day, which readLog finds
	logRead   bool                      // holders has been read
	logFailed bool                      // the history read could not start, failed or was cut
	holders   map[string][]*storyChange // for each of texts, the changes since oldest that hold it
}

// storyChange is one commit's change to one file under stories/: the commit's day, as YYYY-MM-DD on
// git's local clock, and the lines it added and removed, each ending in a newline.
type storyChange struct {
	day            string
	added, removed strings.Builder
}

// gramLen is how many of a text's first bytes holdersOf looks each place in the history up by.
const gramLen = 8

// holdersOf gives, for each of texts, the changes whose added or removed lines hold it, in one pass
// over the history: each place in it is looked up by its next gramLen bytes among the texts that start
// with them, and a text shorter than that is searched for whole. A search of the whole history for
// each of findings.tsv's thousands of texts took tens of seconds.
func holdersOf(changes []*storyChange, texts []string) map[string][]*storyChange {
	byGram := map[string][]string{}
	var short []string
	for _, t := range texts {
		if len(t) < gramLen {
			short = append(short, t)
		} else {
			byGram[t[:gramLen]] = append(byGram[t[:gramLen]], t)
		}
	}
	out := map[string][]*storyChange{}
	for _, c := range changes {
		held := map[string]bool{}
		for _, side := range []string{c.added.String(), c.removed.String()} {
			for i := 0; i+gramLen <= len(side); i++ {
				for _, t := range byGram[side[i:i+gramLen]] {
					held[t] = held[t] || strings.HasPrefix(side[i:], t)
				}
			}
			for _, t := range short {
				held[t] = held[t] || strings.Contains(side, t)
			}
		}
		for t, ok := range held {
			if ok {
				out[t] = append(out[t], c)
			}
		}
	}
	return out
}

// storyHolds reports whether a story file on the board holds text, as `grep -qsF -- <text>
// <board>/stories/*.md` exits 0. A file that cannot be read holds nothing, as grep -s skips it. An
// empty text is in every file that has a line, which is every file but an empty one. text never holds
// a newline, so a match within one line is a match anywhere in the file.
func (b *openBoard) storyHolds(text string) bool {
	if !b.read {
		b.read = true
		paths, _ := b.store.Glob(b.dir, storiesGlob) // its one error is a bad pattern, and storiesGlob is fixed
		for _, p := range paths {
			if data, err := b.store.ReadFile(p); err == nil {
				b.stories = append(b.stories, data)
			}
		}
	}
	for _, data := range b.stories {
		if (text == "" && len(data) > 0) || (text != "" && bytes.Contains(data, []byte(text))) {
			return true
		}
	}
	return false
}

// commitFor is whether a commit on any branch since day 00:00 added or removed text under the
// board's stories/, as `git -C <board> log --all -1 --since="<day> 00:00" -S<text> --format=%h --
// stories` names one. A board in no git repo has none. A git that could not start, exited non-zero
// or was cut is commitFailed: bash read such a run's empty output as none, and Open keeps the row on
// both.
//
// For a YYYY-MM-DD day it asks git no question of its own: it reads the stories' history since the
// oldest row's day once (readLog), and finds the commit as -S does, a change to one file whose added
// lines hold the text a different number of times than its removed lines. A day of any other form
// keeps its own git log -S, as git reads such a --since in ways only git knows.
func (b *openBoard) commitFor(text, day string) commitState {
	if !b.gitAsked {
		b.gitAsked = true
		r, err := b.git("rev-parse", "-q", "--git-dir")
		b.inGit = err == nil && !r.TimedOut && r.Code == 0
	}
	if !b.inGit {
		return commitAbsent
	}
	if !isDay(day) {
		return b.pickaxe(text, day)
	}
	if !b.logRead {
		b.logRead = true
		b.readLog()
	}
	if b.logFailed {
		return commitFailed
	}
	for _, c := range b.holders[text] {
		if c.day >= day && strings.Count(c.added.String(), text) != strings.Count(c.removed.String(), text) {
			return commitFound
		}
	}
	return commitAbsent
}

// pickaxe is commitFor's own git log -S for one text since day 00:00.
func (b *openBoard) pickaxe(text, day string) commitState {
	r, err := b.git("log", "--all", "-1", "--since="+day+" 00:00", "-S"+text, "--format=%h", "--", storiesDir)
	switch {
	case err != nil || r.TimedOut || r.Code != 0:
		return commitFailed
	case strings.TrimRight(r.Stdout, "\n") != "":
		return commitFound
	}
	return commitAbsent
}

// readLog reads every commit's diff under stories/ since b.oldest 00:00, in one git log, and finds the
// changes that hold each of b.texts: each commit's line is a NUL and its day, -U0 leaves only the
// added and removed lines in each hunk, and --text gives a binary file's lines too, as -S searches it. A git that could not start, failed or was cut sets b.logFailed.
func (b *openBoard) readLog() {
	r, err := b.git("log", "--all", "--since="+b.oldest+" 00:00", "-p", "-U0", "--text", "--no-color",
		"--date=short-local", "--format=%x00%cd", "--", storiesDir)
	if err != nil || r.TimedOut || r.Code != 0 {
		b.logFailed = true
		return
	}
	b.holders = holdersOf(parseLog(r.Stdout), b.texts)
}

// parseLog splits readLog's output into one storyChange per file of each commit. A line in a hunk
// starts with +, -, @, a backslash or a space (a context line, which diff.interHunkContext puts
// between two edits even under -U0); any other line ends the hunk, and git's lines between hunks
// (the commit's own, a diff --git and the file's headers) are read only for the day and the file.
func parseLog(out string) []*storyChange {
	var changes []*storyChange
	var day string
	var cur *storyChange
	inHunk := false
	for _, line := range strings.Split(out, "\n") {
		if inHunk && line != "" && strings.IndexByte("+-@\\ ", line[0]) >= 0 {
			switch line[0] {
			case '+':
				cur.added.WriteString(line[1:] + "\n")
			case '-':
				cur.removed.WriteString(line[1:] + "\n")
			}
			continue
		}
		inHunk = false
		switch {
		case strings.HasPrefix(line, "\x00"):
			day, cur = line[1:], nil
		case strings.HasPrefix(line, "diff --git "):
			cur = &storyChange{day: day}
			changes = append(changes, cur)
		case strings.HasPrefix(line, "@@") && cur != nil:
			inHunk = true
		}
	}
	return changes
}

// git runs git -C <board> with args, bounded by GitSeconds.
func (b *openBoard) git(args ...string) (iface.GitResult, error) {
	return b.repo.Run(iface.GitCall{Dir: b.dir, Bound: GitSeconds * time.Second, Args: args})
}
