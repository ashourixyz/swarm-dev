package sections

import (
	"errors"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/redscaresu/swarm-dev/internal/eventsoutcome"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/pyfmt"
	"github.com/redscaresu/swarm-dev/internal/pytext"
	"github.com/redscaresu/swarm-dev/internal/recurring"
	"github.com/redscaresu/swarm-dev/internal/touchesrows"
)

// flowHoldsName is the flow section's name, and its marker bin/sections/flow/holds.
const flowHoldsName = "holds"

func init() {
	Register(FlowRunner, flowHoldsName, Section{Run: flowHolds})
}

// flowHoldsEnvBoard names the board folder, as bin/lib/reports.sh's flow_sections sets it.
const flowHoldsEnvBoard = "SWARM_BOARD"

// The board's story folder and its files' extension.
const (
	flowHoldsStories = "stories"
	flowHoldsExt     = ".md"
)

// The parts of an events.tsv line the section reads.
const (
	flowHoldsColumns = 5 // a line of any other width is skipped
	flowHoldsHold    = "hold"
	flowHoldsStory   = "story"
	flowHoldsDrop    = "drop"
	flowHoldsOk      = "ok"
	flowHoldsOkOpen  = "ok ("
	flowHoldsOkClose = ")"
)

// The reason classes, in the order the totals print, and the end cells of a hold with no build.
const (
	flowHoldsClash   = "clash"
	flowHoldsOther   = "other"
	flowHoldsDropped = "dropped"
	flowHoldsRemoved = "removed"
	flowHoldsOpen    = "open"
	flowHoldsNoEpic  = "-"
)

// flowHoldsGitBound is how long each git call here may run before it is killed: recurring's
// bound, as the Python's calls have none and Repo.Run needs one.
const flowHoldsGitBound = recurring.GitSeconds * time.Second

// flowHoldsLogArgs are the deletion query's flags after BoardLogAt's fixed ones.
var flowHoldsLogArgs = []string{"-s", "--diff-filter=D", "-1", "--format=%H %cI"}

// flowHoldsPR is a reason that names a PR: #<n> or a /pull/<n> URL. Python's \d is any Unicode
// decimal digit, \p{Nd}.
var flowHoldsPR = regexp.MustCompile(`#\p{Nd}|/pull/\p{Nd}`)

// flowHoldsOtherRE is a reason that is other whatever it names: the conductor brief's give-up,
// closed this wave, or not held:. Python's re.I also matches a dotted capital I and a dotless i to
// an i, which Go's (?i) does not, so each i is spelled as the three.
var flowHoldsOtherRE = regexp.MustCompile(`(?i)not held|g[iİı]ve[- ]?up|gave up|closed (?:[iİı]n )?th[iİı]s wave`)

// flowHold is one hold of a ready story: its first hold line's time and reason, its reason's class
// fixed then, and how it ended. A hold built has ended set and how "", one dropped or removed has
// both, and one still open has neither.
type flowHold struct {
	slug, reason, class string
	start, end          pyfmt.Datetime
	ended               bool
	how                 string
}

// flowHoldsGone is the board commit that deleted a story's file and the time of the merge that
// brought it to the default branch: no commit while the file is there or none did, and dated false
// when its time does not parse.
type flowHoldsGone struct {
	commit string
	at     pyfmt.Datetime
	dated  bool
}

// flowHoldsBoard reads the board a section's holds name, through the Input's store and repo. Each
// story's deletion is read once and kept, as lru_cache keeps it.
type flowHoldsBoard struct {
	in   Input
	dir  string
	rows [][]Field
	gone map[string]flowHoldsGone
}

// flowHolds is flow's holds section, which flow_holds.py was: one TSV row per hold of a ready story
// (`swarm.sh hold <slug> <why>`, an events.tsv hold line with outcome `ok (<why>)`), then the held
// minutes of the built holds per reason class.
//   - A hold runs from its first hold line to the story's next ok story line, and held_min is the
//     minutes between, rounded half to even. Later hold lines before its end are the same hold; one
//     after it starts a new one. A reset or a close ends no hold.
//   - A hold that ends with no build shows how: dropped at the slug's next ok drop line, or removed
//     when the board commit that deleted its story file, dated by its merge to the default branch,
//     is at or after the hold. It is open while neither followed.
//   - Its epic is outcomes' rows', else its story file's on the board, else the file's as the
//     deleting commit's parent holds it, else -.
//   - A hold counts in the window when its first line's local day is in it; --epic keeps that
//     epic's.
//   - Its class is fixed at the hold's own time: other for a give-up, closed this wave or not held:
//     reason; else clash when the reason names a PR or, as a whole hyphenated token, a story an ok
//     story line started before the hold; else other. A one-word slug never counts as named.
//   - With no hold in the window it prints one line saying so.
//
// It reads events.tsv as open(path, errors="ignore") does, and git's output as text=True does, so a
// non-UTF-8 answer fails the section with Python's UnicodeDecodeError text. Where the Python raises,
// it fails through in.Fail with Python's text: a naive and an aware time compared or subtracted, a
// row with no slug or epic column (a KeyError, whose text is the quoted key), or a local day out of
// range. A file it cannot read, or a git that cannot start, fails with Go's error text.
func flowHolds(in Input) int {
	f, err := ReadFlow(in.Args, in.Getenv)
	if err != nil {
		_, _ = fmt.Fprintln(in.Stderr, flowHoldsName+": "+err.Error())
		return 2
	}
	text, err := flowHoldsReport(in, f)
	if err != nil {
		return in.Fail(err.Error())
	}
	if _, err := io.WriteString(in.Stdout, text); err != nil {
		return 1
	}
	return 0
}

// flowHoldsReport is the section's text, or the error it fails with.
func flowHoldsReport(in Input, f Flow) (string, error) {
	arg := map[string]string{}
	for _, a := range f.Args {
		arg[a.Key] = a.Value
	}
	b := &flowHoldsBoard{in: in, dir: in.Getenv(flowHoldsEnvBoard), rows: f.Rows, gone: map[string]flowHoldsGone{}}
	lines, err := flowHoldsLines(in.Store, arg["events"])
	if err != nil {
		return "", err
	}
	holds := flowHoldsScan(lines)
	for _, h := range holds {
		if h.ended {
			continue
		}
		gone, err := b.deleted(h.slug)
		if err != nil {
			return "", err
		}
		if !gone.dated {
			continue
		}
		c, err := pyfmt.Compare(gone.at, h.start)
		if err != nil {
			return "", err
		}
		if c >= 0 {
			h.end, h.ended, h.how = gone.at, true, flowHoldsRemoved
		}
	}
	return flowHoldsText(b, holds, arg["since"], arg["until"], arg["epic"])
}

// flowHoldsLines is events.tsv's lines, each without its newline: none when path is not there.
func flowHoldsLines(st iface.Store, path string) ([]string, error) {
	if path == "" {
		return nil, nil
	}
	if _, err := st.Stat(path); err != nil {
		return nil, nil
	}
	data, err := st.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var lines []string
	for _, l := range pytext.Lines(pytext.Text(data, pytext.DecodeIgnore)) {
		lines = append(lines, strings.TrimRight(l, "\n"))
	}
	return lines, nil
}

// flowHoldsScan reads the holds from events.tsv's lines, in the order they started.
func flowHoldsScan(lines []string) []*flowHold {
	started := map[string]bool{}
	held := map[string]*flowHold{} // each slug's open hold
	var holds []*flowHold
	for _, line := range lines {
		f := strings.Split(line, "\t")
		if len(f) != flowHoldsColumns {
			continue
		}
		cmd, _, _ := strings.Cut(f[1], ":")
		t, ok := pyfmt.FromISO(f[0])
		if cmd == "" || !ok {
			continue
		}
		o, slug := eventsoutcome.Outcome(f), f[2]
		switch {
		case cmd == flowHoldsHold && strings.HasPrefix(o, flowHoldsOkOpen) && strings.HasSuffix(o, flowHoldsOkClose) && held[slug] == nil:
			reason := o[len(flowHoldsOkOpen) : len(o)-len(flowHoldsOkClose)]
			h := &flowHold{slug: slug, start: t, reason: reason, class: flowHoldsClass(reason, started, slug)}
			held[slug] = h
			holds = append(holds, h)
		case cmd == flowHoldsStory && o == flowHoldsOk:
			started[slug] = true
			if h := held[slug]; h != nil {
				h.end, h.ended = t, true
				delete(held, slug)
			}
		case cmd == flowHoldsDrop && strings.HasPrefix(o, flowHoldsOk) && held[slug] != nil:
			h := held[slug]
			h.end, h.ended, h.how = t, true, flowHoldsDropped
			delete(held, slug)
		}
	}
	return holds
}

// flowHoldsClass is reason's class, with started the stories an ok story line started so far; the
// held story itself never counts as named.
func flowHoldsClass(reason string, started map[string]bool, self string) string {
	if flowHoldsOtherRE.MatchString(reason) {
		return flowHoldsOther
	}
	if flowHoldsPR.MatchString(reason) {
		return flowHoldsClash
	}
	for _, s := range flowHoldsSlugs(reason) {
		if s != self && started[s] {
			return flowHoldsClash
		}
	}
	return flowHoldsOther
}

// flowHoldsSlugs is re.findall(r"(?<![\w./-])[a-z0-9]+(?:-[a-z0-9]+)+(?![\w/-])", text): each
// hyphenated token of ASCII lower-case letters and digits, with no word character, ., / or - just
// before it and no word character, / or - just after it. RE2 has no lookaround, so the bounds are
// found by hand. The greedy match is the only one that can pass: any shorter one ends before a
// letter, a digit or a -, which the lookahead refuses.
func flowHoldsSlugs(text string) []string {
	rs := []rune(text)
	var out []string
	for i := 0; i < len(rs); {
		if !flowHoldsSlugRune(rs[i]) || i > 0 && flowHoldsBefore(rs[i-1]) {
			i++
			continue
		}
		j := flowHoldsRun(rs, i)
		parts := 0
		for j+1 < len(rs) && rs[j] == '-' && flowHoldsSlugRune(rs[j+1]) {
			j = flowHoldsRun(rs, j+1)
			parts++
		}
		if parts > 0 && (j == len(rs) || !flowHoldsAfter(rs[j])) {
			out = append(out, string(rs[i:j]))
			i = j
			continue
		}
		i++
	}
	return out
}

// flowHoldsRun is the end of the run of slug runes in rs from i.
func flowHoldsRun(rs []rune, i int) int {
	for i < len(rs) && flowHoldsSlugRune(rs[i]) {
		i++
	}
	return i
}

// flowHoldsSlugRune reports whether r is in [a-z0-9].
func flowHoldsSlugRune(r rune) bool { return r >= 'a' && r <= 'z' || r >= '0' && r <= '9' }

// flowHoldsBefore reports whether r, just before a token, keeps it from being a slug: [\w./-].
func flowHoldsBefore(r rune) bool { return r == '.' || flowHoldsAfter(r) }

// flowHoldsAfter reports whether r, just after a token, keeps it from being a slug: [\w/-].
func flowHoldsAfter(r rune) bool { return r == '/' || r == '-' || flowHoldsWord(r) }

// flowHoldsWord is Python's \w on a str: a letter, a number or _. It matches the same code points as
// python3 3.14's, checked over every code point on 2026-12-09, but for those Unicode 17 added: Go's
// tables are Unicode 17 and that Python's Unicode 16, so Go also counts the letters and digits new in
// 17.
func flowHoldsWord(r rune) bool { return r == '_' || unicode.IsLetter(r) || unicode.IsNumber(r) }

// flowHoldsText is the section's text over holds: each hold in the window, of epic when one is
// given, then the class totals; or the no-hold line.
func flowHoldsText(b *flowHoldsBoard, holds []*flowHold, since, until, epic string) (string, error) {
	totals := map[string]int{flowHoldsClash: 0, flowHoldsOther: 0}
	var shown []string
	for _, h := range holds {
		e, err := b.epic(h.slug)
		if err != nil {
			return "", err
		}
		day, err := pyfmt.LocalDate(h.start)
		if err != nil {
			return "", err
		}
		if since > day || day > until || epic != "" && e != epic {
			continue
		}
		cell := h.how
		switch {
		case h.ended && h.how == "":
			us, err := pyfmt.Sub(h.end, h.start)
			if err != nil {
				return "", err
			}
			mins, err := pyfmt.Round(pyfmt.TotalSeconds(us) / 60)
			if err != nil {
				return "", err
			}
			totals[h.class] += mins
			cell = strconv.Itoa(mins)
		case !h.ended:
			cell = flowHoldsOpen
		}
		shown = append(shown, h.slug+"\t"+e+"\t"+h.reason+"\t"+cell)
	}
	if len(shown) == 0 {
		of := ""
		if epic != "" {
			of = " of epic " + epic
		}
		return "no hold" + of + " in the window\n", nil
	}
	var s strings.Builder
	s.WriteString("story\tepic\treason\theld_min\n")
	for _, l := range shown {
		s.WriteString(l + "\n")
	}
	s.WriteString("\nclass\theld_min\n")
	for _, k := range []string{flowHoldsClash, flowHoldsOther} {
		s.WriteString(k + "\t" + strconv.Itoa(totals[k]) + "\n")
	}
	return s.String(), nil
}

// file is the story file of slug on the board, joined as os.path.join joins it.
func (b *flowHoldsBoard) file(slug string) string {
	return flowHoldsJoin(flowHoldsJoin(b.dir, flowHoldsStories), slug+flowHoldsExt)
}

// flowHoldsJoin is os.path.join(a, p): p alone when it is absolute.
func flowHoldsJoin(a, p string) string {
	switch {
	case strings.HasPrefix(p, "/"):
		return p
	case a == "" || strings.HasSuffix(a, "/"):
		return a + p
	}
	return a + "/" + p
}

// epic is slug's epic: the first of outcomes' rows for slug with an epic; else its story file's on
// the board, bad UTF-8 replaced; else its file's as the deleting commit's parent holds it; stripped,
// and - when empty.
func (b *flowHoldsBoard) epic(slug string) (string, error) {
	e, err := b.rowsEpic(slug)
	if err != nil {
		return "", err
	}
	f := b.file(slug)
	switch {
	case e == "" && b.in.Store.IsFile(f):
		data, err := b.in.Store.ReadFile(f)
		if err != nil {
			return "", err
		}
		e = touchesrows.FrontText(pytext.Text(data, pytext.DecodeReplace))["epic"]
	case e == "":
		gone, err := b.deleted(slug)
		if err != nil || gone.commit == "" {
			return flowHoldsOrNone(e), err
		}
		text, err := b.show(gone.commit + "^:./" + flowHoldsStories + "/" + slug + flowHoldsExt)
		if err != nil {
			return "", err
		}
		e = touchesrows.FrontText(text)["epic"]
	}
	return flowHoldsOrNone(e), nil
}

// flowHoldsOrNone is e stripped, or - when that leaves nothing.
func flowHoldsOrNone(e string) string {
	if e = strings.TrimFunc(e, flowHoldsSpace); e == "" {
		return flowHoldsNoEpic
	}
	return e
}

// flowHoldsSpace is Python's str.isspace on one character: Go's unicode.IsSpace and U+001C to
// U+001F.
func flowHoldsSpace(r rune) bool { return unicode.IsSpace(r) || r >= '\x1c' && r <= '\x1f' }

// rowsEpic is the epic of the first of outcomes' rows for slug that has one, or "". A row with no
// slug column, or slug's row with no epic column, fails as Python's KeyError does.
func (b *flowHoldsBoard) rowsEpic(slug string) (string, error) {
	for _, row := range b.rows {
		s, ok := flowHoldsField(row, "slug")
		if !ok {
			return "", flowHoldsKeyError("slug")
		}
		if s != slug {
			continue
		}
		e, ok := flowHoldsField(row, "epic")
		if !ok {
			return "", flowHoldsKeyError("epic")
		}
		if e != "" {
			return e, nil
		}
	}
	return "", nil
}

// flowHoldsField is row's value for key, and whether it has one.
func flowHoldsField(row []Field, key string) (string, bool) {
	for _, c := range row {
		if c.Key == key {
			return c.Value, true
		}
	}
	return "", false
}

// flowHoldsKeyError is str(KeyError(key)): the key in quotes.
func flowHoldsKeyError(key string) error { return errors.New("'" + key + "'") }

// deleted is the board commit that deleted slug's story file, dated by the merge that brought it to
// the default branch (recurring.BoardRef): none while the file is there, with no ref, or when git
// fails. Its answer is kept.
func (b *flowHoldsBoard) deleted(slug string) (flowHoldsGone, error) {
	if g, ok := b.gone[slug]; ok {
		return g, nil
	}
	g, err := b.readDeleted(slug)
	if err == nil {
		b.gone[slug] = g
	}
	return g, err
}

// readDeleted reads deleted's answer. BoardRef's failure on a board that is no git repo is no error
// here, as the Python's git calls are quiet.
func (b *flowHoldsBoard) readDeleted(slug string) (flowHoldsGone, error) {
	if b.in.Store.IsFile(b.file(slug)) {
		return flowHoldsGone{}, nil
	}
	ref, err := recurring.BoardRef(b.in.Repo, b.dir)
	var failed *recurring.GitError
	if err != nil && !errors.As(err, &failed) {
		return flowHoldsGone{}, err
	}
	if ref == "" {
		return flowHoldsGone{}, nil
	}
	q := recurring.LogQuery{Ref: ref, Args: flowHoldsLogArgs, Paths: []string{"./" + flowHoldsStories + "/" + slug + flowHoldsExt}}
	stdout, stderr, err := recurring.BoardLogAt(b.in.Repo, b.dir, q)
	if err != nil && !errors.As(err, &failed) {
		return flowHoldsGone{}, err
	}
	text, derr := flowHoldsDecode(stdout, stderr)
	if derr != nil {
		return flowHoldsGone{}, derr
	}
	if err != nil {
		text = ""
	}
	commit, t, _ := strings.Cut(strings.TrimFunc(text, flowHoldsSpace), " ")
	g := flowHoldsGone{commit: commit}
	if t != "" {
		g.at, g.dated = pyfmt.FromISO(t)
	}
	return g, nil
}

// show is `git show <object>` in the board, as text=True decodes it: "" when git exits non-zero or
// is cut short.
func (b *flowHoldsBoard) show(object string) (string, error) {
	got, err := b.in.Repo.Run(iface.GitCall{Dir: b.dir, Bound: flowHoldsGitBound, Args: []string{"show", object}})
	if err != nil {
		return "", err
	}
	text, err := flowHoldsDecode([]byte(got.Stdout), []byte(got.Stderr))
	if err != nil || got.Code != 0 || got.TimedOut {
		return "", err
	}
	return text, nil
}

// flowHoldsDecode is a git's stdout as subprocess's text=True gives it, failing with Python's
// UnicodeDecodeError text when its stdout, or then its stderr, is not UTF-8.
func flowHoldsDecode(stdout, stderr []byte) (string, error) {
	text, err := pytext.Strict(stdout)
	if err != nil {
		return "", err
	}
	if _, err := pytext.Strict(stderr); err != nil {
		return "", err
	}
	return text, nil
}
