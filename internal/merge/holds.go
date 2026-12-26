package merge

// merge's money holds and its minor-release note, rule for rule from bin/lib/merge.sh: merge_hold,
// costs_note, merge_pr's costs check on a --board or --lead PR (and an --asked-file run's), minor_note and
// port_unlisted. Every read comes in as a func, called in bash's order and only where bash calls it, so
// this starts no process. A refusal goes back as text with its hold kind, for merge's one refusal path,
// and each events.tsv line goes to a recorder func. cmd/swarm/merge_reads.go gives the reads, and
// the binary's merge (cmd/swarm/merge.go) runs it.

import "strings"

// HoldMoneyKind is the hold kind of every hold here, record_event's hold=money: a story that cannot be
// read holds on money too, as it fails closed.
const HoldMoneyKind = "money"

// holdEvent is the kind of every events.tsv line these write.
const holdEvent = "merge"

// holdUnreadable is costs_value's answer for a story whose costs: it cannot read.
const holdUnreadable = "unreadable"

// holdFields is what bash's read splits a line on (IFS's default, less the newline a line never holds).
const holdFields = " \t"

// holdTests starts every path the patch gate ships as a patch on its own.
const holdTests = "tests/"

// holdPortStops are port_unlisted's exits for a read a HUP, an INT or a TERM stopped (128 plus its
// number), which stop merge.
var holdPortStops = map[int]bool{129: true, 130: true, 143: true}

// HoldVerdict is what a hold makes of a PR. The zero HoldVerdict lets merge go on.
type HoldVerdict struct {
	Refusal string // merge's refusal, which it records and dies with; "" lets merge go on
	Hold    string // the refusal's hold kind, its hold=<kind> field; "" for none
	Target  string // the item the refusal is recorded under; "" for the one merge already has
}

// HoldOut is where the holds write: Say prints a line on stdout, Warn one on stderr, and Record logs
// one events.tsv line, given record_event's fields in order.
type HoldOut struct {
	Say    func(line string)
	Warn   func(line string)
	Record func(fields ...string)
}

// HoldMoney is merge_hold's PR and its reads.
type HoldMoney struct {
	Board string // the board's folder, BOARD
	URL   string // the PR's URL
	// Held is pr_held <url> raw: why the PR waits for the user's merge, from money_why's raw walk, which
	// costs_lifted does not empty, or "" for none. A why for a story that cannot be read, or a walk
	// that failed, starts with the URL; any other starts with a story's slug.
	Held func(url string) string
	// Lifted is costs_lifted: merge = agent and merge_costs = on.
	Lifted func() bool
	// Value is costs_value <story file>: the story's costs: value.
	Value func(story string) string
	Asked bool // an --asked-file run: the user asked for this PR's merge
}

// HoldLifted is merge_hold's COSTS_LIFTED over one merge run: the lifted line Money set, under
// costs_lifted or for an --asked-file run, which Note says once. Its zero value holds no line.
type HoldLifted struct {
	line string
}

// Money is merge_hold: when Held holds the PR, a refusal with hold=money, recorded under the first word
// of the why (the story's slug, or the URL). Under costs_lifted a why that names a story is no hold: it
// sets the line Note says, naming the story and its costs: value, and merge goes on. With Asked it is no
// hold either, and AskedMoneyLine is the one line, costs_lifted or not, unless the story's costs: reads
// holdUnreadable, which Asked never lifts. A why that starts with the URL holds under both, so a story
// that cannot be read is never lifted.
func (l *HoldLifted) Money(m HoldMoney) HoldVerdict {
	why := holdLine(m.Held(m.URL))
	if why == "" {
		return HoldVerdict{}
	}
	slug, _, _ := strings.Cut(why, " ")
	value := func() string { return holdLine(m.Value(m.Board + "/stories/" + slug + ".md")) }
	switch {
	case slug == m.URL:
	case m.Asked && value() != holdUnreadable:
		l.line = AskedMoneyLine(slug)
		return HoldVerdict{}
	case m.Lifted():
		l.line = "costs: " + slug + " has costs: " + value() + ", merged under merge_costs = on"
		return HoldVerdict{}
	}
	return HoldVerdict{Refusal: "held: " + why + "; the user merges it", Hold: HoldMoneyKind, Target: slug}
}

// Note is costs_note: the line Money set, printed and recorded under target, the item merge merges,
// with no hold field, then cleared, so a second Note says nothing. Never under the story the line
// names, which may be a stacked parent whose last merge line would then hide its own hold.
func (l *HoldLifted) Note(target string, out HoldOut) {
	if l.line == "" {
		return
	}
	out.Say(l.line)
	out.Record(holdEvent, target, l.line)
	l.line = ""
}

// HoldDiff is the --board, --lead and --asked-file costs check's PR and its reads.
type HoldDiff struct {
	Route string // the run's flag, --board, --lead or --asked-file, which starts the unreadable diff's refusal
	URL   string // the PR's URL
	// Diff is gh pr diff <n> --repo <repo> --color never under its deadline: the diff, or an error for
	// a read that failed or timed out.
	Diff func() (string, error)
	// Path is costsdiff.Path: the first file whose added or removed lines change a costs: line, or "". On a
	// story PR it passes over the deletion of the PR's own story file.
	Path func(diff string) string
	// Lifted is costs_lifted, as HoldMoney's.
	Lifted func() bool
}

// HoldCostsDiff is merge_pr's costs check on a --board or --lead PR, or an --asked-file run's, which could
// lift a hold before it merges (costs: money to none, or a story deleted). A diff it cannot read refuses,
// so it never reads as one with no costs: line. The diff goes to Path as bash's here-string hands it on: its
// trailing newlines cut, then one put back. A costs: line changed is held with hold=money, unless
// costs_lifted, when it is printed and recorded under target with no hold field, as Note's line is.
func HoldCostsDiff(d HoldDiff, target string, out HoldOut) HoldVerdict {
	diff, err := d.Diff()
	if err != nil {
		return HoldVerdict{Refusal: d.Route + ": gh cannot read the diff of " + d.URL + ", so whether it changes a costs: line is unknown"}
	}
	p := d.Path(holdLine(diff) + "\n")
	if p == "" {
		return HoldVerdict{}
	}
	if d.Lifted() {
		why := "costs: " + d.URL + " changes a costs: line in " + p + ", merged under merge_costs = on"
		out.Say(why)
		out.Record(holdEvent, target, why)
		return HoldVerdict{}
	}
	return HoldVerdict{Refusal: "held: " + d.URL + " changes a costs: line in " + p + "; the user merges it", Hold: HoldMoneyKind}
}

// HoldMinor is minor_note's PR and its reads.
type HoldMinor struct {
	Story  string // the item in review's file, merge_pr's f
	Board  string // the board's folder, BOARD
	Repo   string // the PR's owner/repo
	Target string // the story's slug, MERGE_TARGET, or an Unlisted PR's URL
	// Rel is board_rel: the board's folder from the project root, ending in /, or "" for a board at the
	// root, whose own paths (BoardPaths, board_paths) stand in for a folder.
	Rel        string
	BoardPaths []string
	// Text is the story file's text, or an error for a file it cannot read.
	Text func(path string) (string, error)
	// IsTrue is the patch gate's judge rule (internal/release): whether key's value in the story's front
	// matter, cut at its first # and then its trailing blanks, is exactly true.
	IsTrue func(text, key string) bool
	// Own is plugin_own <repo>: whether repo is this plugin's own.
	Own func(repo string) bool
	// Files is pinned_files: the PR's files at the pinned head, a "<status> <path>" line each, or an
	// error for a read that failed.
	Files func() (string, error)
	// Unlisted is an --asked-file run's PR that no story or epic lists: it has no Story.
	Unlisted bool
}

// HoldMinorNote is minor_note: before merge merges a story PR in this plugin's own repo, the note that
// the story has neither fix: true nor port: true, so the retro gate refuses a patch after it and the
// next release is a minor. It says nothing for an item that is not a story, a story file it cannot
// read, a story with either key true, a PR in another repo, and a PR whose files are all under tests/
// or on the board, one under tests/ at least, which the gate ships as a patch too. An Unlisted PR has no
// story to hold either key, so it gets a note of its own, unless its files are all under tests/ or on the
// board. A failed read of the files still says the note. It never refuses.
func HoldMinorNote(m HoldMinor, out HoldOut) {
	note := holdMinorText(m)
	if note == "" || !m.Own(m.Repo) {
		return
	}
	if fl, err := m.Files(); err == nil && holdPatchOnly(m, fl) {
		return
	}
	out.Say("note: " + m.Target + note)
}

// holdMinorText is the note's words after its target, or "" for an item the note says nothing of: one
// that is not a story, a story file it cannot read, or a story with fix: or port: true.
func holdMinorText(m HoldMinor) string {
	if m.Unlisted {
		return " is in no story, so it has no fix: true or port: true, and the next release after it is a minor"
	}
	if !strings.HasPrefix(m.Story, m.Board+"/stories/") {
		return ""
	}
	txt, err := m.Text(m.Story)
	if err != nil {
		return ""
	}
	for _, k := range []string{"fix", "port"} {
		if m.IsTrue(txt, k) {
			return ""
		}
	}
	return " has no fix: true or port: true, so the next release after it is a minor"
}

// holdPatchOnly reports whether every path of fl, pinned_files' lines, is under tests/ or on the board
// (under Rel, or on BoardPaths for a board at the root), one under tests/ at least unless the PR is
// Unlisted. A path anywhere else ends the walk with false.
func holdPatchOnly(m HoldMinor, fl string) bool {
	tests := m.Unlisted
	for line := range strings.SplitSeq(holdLine(fl), "\n") {
		p := holdPath(line)
		switch {
		case strings.HasPrefix(p, holdTests):
			tests = true
		case m.Rel != "" && strings.HasPrefix(p, m.Rel):
		case m.Rel == "" && OnBoard(p, m.BoardPaths):
		default:
			return false
		}
	}
	return tests
}

// holdPath is the path of one "<status> <path>" line as `read -r _ p` takes it: the first field
// dropped, and the blanks around the rest.
func holdPath(line string) string {
	f := strings.TrimLeft(line, holdFields)
	i := strings.IndexAny(f, holdFields)
	if i < 0 {
		return ""
	}
	return strings.Trim(f[i:], holdFields)
}

// HoldPort is port_unlisted's story PR and its read.
type HoldPort struct {
	URL, Repo, N, Head, Base, HeadRef string
	// Read is _reader port-unlisted through release_reader --failed-line, given the repo, number, head,
	// base and head branch: its stdout and its exit.
	Read func(repo, n, head, base, headRef string) (string, int)
}

// HoldPortUnlisted is port_unlisted: before merge merges a story PR in this plugin's own repo, the
// refusal of a port: true story's PR that changes a tests/ file its touches on the base do not list,
// as merge --release would refuse the next patch over it. Only an answer that starts as that refusal
// refuses, with no hold field. A read a HUP, INT or TERM stopped refuses too. Anything else, a failed
// read included, warns on one line, naming the answer's last line less its failed: , and lets merge
// go on: a wrong refusal would hold a good PR, and merge --release checks it again.
func HoldPortUnlisted(p HoldPort, out HoldOut) HoldVerdict {
	got, rc := p.Read(p.Repo, p.N, p.Head, p.Base, p.HeadRef)
	got = holdLine(got)
	switch {
	case rc == 0 && got == "":
		return HoldVerdict{}
	case rc == 0 && strings.HasPrefix(got, "#"+p.N+" changes "):
		return HoldVerdict{Refusal: got}
	case holdPortStops[rc]:
		return HoldVerdict{Refusal: "stopped while it read whether the story's touches list each tests/ file " + p.URL + " changes"}
	}
	last := got[strings.LastIndexByte(got, '\n')+1:]
	out.Warn("warning: merge: cannot tell whether the story's touches list each tests/ file " + p.URL + " changes (" + strings.TrimPrefix(last, "failed: ") + "); merge --release checks it again")
	return HoldVerdict{}
}

// holdLine is s as a bash $( ) keeps it: its trailing newlines cut.
func holdLine(s string) string {
	return strings.TrimRight(s, "\n")
}

// HoldFreezeFile is the lead's release freeze file under the project: one line, `<version> <time>`.
const HoldFreezeFile = ".swarm/release-freeze"

// HoldFreeze is the release freeze's route and its read of the freeze file.
type HoldFreeze struct {
	Route string // merge's route: "" for a story PR (a fix-main story's too), --board, --lead or --release
	// Read is the freeze file's text, found false for a file that is not there, or an error for one
	// that is there but cannot be read.
	Read func() (text string, found bool, err error)
}

// HoldRelease is the release freeze: while the lead's freeze file is there, the refusal of every merge
// but --release's, which is the release the freeze is for. A file there with no `<version> <time>`
// first line, or one that cannot be read, holds too, so a freeze never fails open. No file lets merge
// go on.
func HoldRelease(f HoldFreeze) string {
	if f.Route == RouteRelease {
		return ""
	}
	text, found, err := f.Read()
	if err == nil && !found {
		return ""
	}
	const rerun = "; rerun this merge after the lead lifts it"
	line, _, _ := strings.Cut(text, "\n")
	fields := strings.Fields(line)
	if err != nil || len(fields) != 2 {
		return "held: release freeze file " + HoldFreezeFile + " cannot be read" + rerun
	}
	return "held: release freeze for v" + strings.TrimPrefix(fields[0], "v") + " since " + fields[1] + rerun
}
