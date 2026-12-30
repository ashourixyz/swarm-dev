// Package scarreview holds the rules of swarm.sh _scar-review: which of the lead's memory notes and
// CLAUDE.md lines name swarm-dev, whether a change in the installed version covers each one, and the
// edits and the issue draft that follow, and which of the lead's own scripts do a job swarm-dev now
// does (scripts.go). A lead's notes gather workarounds for swarm-dev's gaps, and once a release closes
// a gap the note still steers the lead; this review finds those.
//
// It reads no file and starts no process: cmd/swarm/scar_review.go reads the notes and scripts, the installed
// docs and the release notes, asks the user, and runs gh only after a yes.
package scarreview

import (
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Verdict is what the review found for one note or line.
type Verdict string

// The four verdicts.
const (
	// Covered: a release note of the installed version names the same PR or issue.
	Covered Verdict = "covered"
	// Unclear: a doc line names the same PR or issue, or a release note the same swarm-dev command or
	// setting, but nothing says the gap is closed: a doc names a PR as history too. A PR or issue that
	// two or more notes name does not count on a doc line.
	Unclear Verdict = "unclear"
	// Check: a docs line that changed since the older version names a swarm.sh command, flag or setting
	// key the note quotes. The lead reads those lines and decides.
	Check Verdict = "check"
	// StillNeeded: nothing in the installed version names it.
	StillNeeded Verdict = "still needed"
)

// The sources an item comes from. Each starts the item's ID.
const (
	SourceMemory  = "memory"         // a note in Claude Code's memory folder for the project
	SourceUser    = "user-claude"    // a line of the user's own CLAUDE.md
	SourceProject = "project-claude" // a line of the project's CLAUDE.md
)

// idSep joins an item's source and its file name or line number in its ID.
const idSep = ":"

// The words that mark a note or line as one about swarm-dev, matched in any case.
var swarmWords = []string{"swarm-dev", "swarm.sh"}

// Item is one memory note, or one CLAUDE.md line, that names swarm-dev.
type Item struct {
	ID     string // memory:<file>, user-claude:<n> or project-claude:<n>
	Source string // one of the Source constants
	File   string // the note's file name, for a memory note
	Line   int    // the line's number from 1, for a CLAUDE.md line; 0 for a note
	Name   string // a note's name: value (its file name when it has none), or the line, trimmed
	Text   string // the whole note, or the line
}

// Words is what else, beyond swarmWords, marks a note or line as one about swarm-dev.
type Words struct {
	// Board is the board's folders as a note names them, such as board/stories/.
	Board []string
	// Settings is the project's setting keys. Only a key with an underscore counts, since a bare
	// key such as merge or codex is a common word.
	Settings []string
}

// settingKeys is the keys of w.Settings that count: those with an underscore.
func (w Words) settingKeys() []string {
	var keys []string
	for _, k := range w.Settings {
		if strings.Contains(k, "_") {
			keys = append(keys, k)
		}
	}
	return keys
}

// Names reports whether text names swarm-dev: swarm-dev or swarm.sh in any case, a setting key with
// an underscore, or one of the board's folders.
func Names(text string, w Words) bool {
	low := strings.ToLower(text)
	for _, s := range swarmWords {
		if strings.Contains(low, s) {
			return true
		}
	}
	for _, k := range w.settingKeys() {
		if strings.Contains(low, strings.ToLower(k)) {
			return true
		}
	}
	for _, b := range w.Board {
		if b != "" && strings.Contains(text, b) {
			return true
		}
	}
	return false
}

// NoteItem gives the item for the memory note file holding data, and true; or false when the note
// names no swarm-dev word (Names).
func NoteItem(file string, data []byte, w Words) (Item, bool) {
	text := strings.ToValidUTF8(string(data), "�")
	if !Names(text, w) {
		return Item{}, false
	}
	name := frontName(text)
	if name == "" {
		name = file
	}
	return Item{ID: SourceMemory + idSep + file, Source: SourceMemory, File: file, Name: name, Text: text}, true
}

// frontFence opens and closes a note's front matter.
const frontFence = "---"

// frontName is the name: value of text's front matter, its spaces and quotes trimmed, or "".
func frontName(text string) string {
	lines := splitLines(text)
	if len(lines) == 0 || strings.TrimSpace(lines[0]) != frontFence {
		return ""
	}
	for _, l := range lines[1:] {
		if strings.TrimSpace(l) == frontFence {
			return ""
		}
		if v, ok := strings.CutPrefix(l, "name:"); ok {
			return strings.Trim(strings.TrimSpace(v), `"'`)
		}
	}
	return ""
}

// LineItems gives an item for each line of data, a CLAUDE.md from source, that names swarm-dev.
func LineItems(source string, data []byte, w Words) []Item {
	var items []Item
	for i, l := range splitLines(strings.ToValidUTF8(string(data), "�")) {
		if Names(l, w) {
			n := i + 1
			items = append(items, Item{ID: source + idSep + strconv.Itoa(n), Source: source, Line: n,
				Name: strings.TrimSpace(l), Text: l})
		}
	}
	return items
}

// splitLines splits text at each LF, a CR before it dropped, with no empty last line for a text that
// ends in a newline.
func splitLines(text string) []string {
	if text == "" {
		return nil
	}
	lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	for i, l := range lines {
		lines[i] = strings.TrimSuffix(l, "\r")
	}
	return lines
}

// Change is one line of the installed version that may cover a note: a release note's line, or a doc
// line that names a PR or issue.
type Change struct {
	Where   string // the PR the line names or the release's page, or <file>:<n> for a doc line
	Line    string // the line, trimmed
	Release bool   // a release note's line, which says the change shipped
	New     bool   // a doc line the older version's same doc does not hold (NewDocLines)
}

// The lines of the block the upgrade's what's-new read writes (internal/whatsnew.Write) that ParseNotes reads.
const (
	notesHeader = "What changed from "
	notesTo     = " to "
	notesTag    = "## v"
	notesIndent = "  "
)

// ParseNotes reads the block the upgrade's what's-new read writes: the version it starts from (from its first line,
// "What changed from <from> to <to>:"), and a Change for each indented line under a "## v<x.y.z>"
// heading, newest release first. Each change's Where is the first PR on repo the line names, or that
// release's page. A line that read wrote for a release it could not read is not indented, so it is no
// change. from is "" when the block has no first line of that form.
func ParseNotes(block []byte, repo string) (from string, changes []Change) {
	tag := ""
	for _, l := range splitLines(string(block)) {
		if rest, ok := strings.CutPrefix(l, notesHeader); ok && from == "" {
			from, _, _ = strings.Cut(rest, notesTo)
			continue
		}
		if v, ok := strings.CutPrefix(l, notesTag); ok {
			tag = "v" + strings.TrimSpace(v)
			continue
		}
		if tag == "" || !strings.HasPrefix(l, notesIndent) || strings.TrimSpace(l) == "" {
			continue
		}
		where := "https://github.com/" + repo + "/releases/tag/" + tag
		for _, r := range refsIn(l, repo) {
			if r.pull {
				where = r.url(repo)
				break
			}
		}
		changes = append(changes, Change{Where: where, Line: tag + ": " + strings.TrimSpace(l), Release: true})
	}
	return from, changes
}

// DocChanges gives a Change for each line of the doc named name (as the report shows it, such as
// AGENTS.md or docs/running.md) that names a PR or issue on repo.
func DocChanges(name string, data []byte, repo string) []Change {
	var out []Change
	for i, l := range splitLines(strings.ToValidUTF8(string(data), "�")) {
		if len(refsIn(l, repo)) > 0 {
			out = append(out, Change{Where: name + ":" + strconv.Itoa(i+1), Line: strings.TrimSpace(l)})
		}
	}
	return out
}

// ref is one PR or issue on the plugin's repo: its number, and whether a pull URL named it. GitHub
// numbers PRs and issues from one count, so the number alone is the record.
type ref struct {
	num  int
	pull bool
}

// url is the page of r on repo.
func (r ref) url(repo string) string {
	kind := "issues"
	if r.pull {
		kind = "pull"
	}
	return "https://github.com/" + repo + "/" + kind + "/" + strconv.Itoa(r.num)
}

// refURL is a GitHub PR or issue page; refShort is <owner>/<repo>#<n> or <repo>#<n>.
var (
	refURL   = regexp.MustCompile(`(?i)https?://github\.com/([\w.-]+/[\w.-]+)/(pull|issues)/([0-9]+)`)
	refShort = regexp.MustCompile(`(?:^|[^\w./-])([\w.-]+(?:/[\w.-]+)?)#([0-9]+)\b`)
)

// refsIn gives the PRs and issues on repo (owner/name, in any case) that text names, by URL or as
// <owner>/<repo>#<n> or <name>#<n>, in the order it names them.
func refsIn(text, repo string) []ref {
	var out []ref
	for _, m := range refURL.FindAllStringSubmatch(text, -1) {
		if n, err := strconv.Atoi(m[3]); err == nil && strings.EqualFold(m[1], repo) {
			out = append(out, ref{num: n, pull: strings.EqualFold(m[2], "pull")})
		}
	}
	_, name, _ := strings.Cut(repo, "/")
	for _, m := range refShort.FindAllStringSubmatch(text, -1) {
		n, err := strconv.Atoi(m[2])
		if err != nil {
			continue
		}
		if strings.EqualFold(m[1], repo) || strings.EqualFold(m[1], name) {
			out = append(out, ref{num: n})
		}
	}
	return out
}

// commandRef is a swarm.sh command, or a swarm-dev slash command, as a note or a release line names it.
var commandRef = regexp.MustCompile(`(?i)(swarm\.sh [a-z_][a-z0-9_-]*|/swarm-dev:[a-z][a-z-]*)`)

// terms gives the swarm-dev commands and setting keys text names, lower-cased, sorted and each once.
func terms(text string, w Words) []string {
	low := strings.ToLower(text)
	out := commandRef.FindAllString(low, -1)
	for _, k := range w.settingKeys() {
		if strings.Contains(low, strings.ToLower(k)) {
			out = append(out, strings.ToLower(k))
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// Result is the verdict on one item: for covered, unclear and check, the first change that led to it,
// what both name, and how many more changes did.
type Result struct {
	Item    Item
	Verdict Verdict
	By      Change
	Shared  string   // the PR, issue, command, flag or setting the item and By both name
	More    int      // how many more changes would give the same verdict
	Also    []string // the Where of the first of those, at most alsoMax
}

// alsoMax is how many more changes' Where a result keeps, beside By's.
const alsoMax = 2

// Review gives each item's verdict against changes (release lines first, then doc lines), in the
// items' order. An item is covered when a release line, which says what shipped, names a PR or issue it
// names: an exact record, never a likeness of words. It is unclear when a doc line names a PR or issue
// it names, as a doc may name a PR as history, or when a release line names a swarm-dev command or
// setting key it names. A doc line's PR or issue counts only when no other item names it too. It is
// check when a new doc line (NewDocLines) names a command, flag or setting key it quotes, which counts
// over a release line's command or key alone, since it names the docs lines to read. Otherwise it is
// still needed.
func Review(items []Item, changes []Change, repo string, w Words) []Result {
	shared := sharedNums(items, repo)
	out := make([]Result, 0, len(items))
	for _, it := range items {
		out = append(out, judge(it, changes, repo, w, shared))
	}
	return out
}

// judge is Review for one item, the numbers in shared named by other items too.
func judge(it Item, changes []Change, repo string, w Words, shared map[int]bool) Result {
	irefs := refsIn(it.Text, repo)
	own := without(irefs, shared)
	iterms := terms(it.Text, w)
	iquoted := quoted(it.Text, w)
	covered := Result{Item: it, Verdict: Covered}
	unclear := Result{Item: it, Verdict: Unclear}
	check := Result{Item: it, Verdict: Check}
	byTerm := Result{Item: it, Verdict: Unclear} // a release line's command or key alone
	for _, c := range changes {
		switch {
		case c.Release:
			if r, ok := sharedRef(irefs, refsIn(c.Line, repo)); ok {
				add(&covered, c, r.url(repo))
			} else if t, ok := sharedTerm(iterms, terms(c.Line, w)); ok {
				add(&byTerm, c, t)
			}
		case c.New:
			if t, ok := namedTerm(iquoted, c.Line); ok {
				add(&check, c, t)
			}
		default:
			if r, ok := sharedRef(own, refsIn(c.Line, repo)); ok {
				add(&unclear, c, r.url(repo))
			}
		}
	}
	for _, r := range []Result{covered, unclear, check, byTerm} {
		if r.Shared != "" {
			return r
		}
	}
	return Result{Item: it, Verdict: StillNeeded}
}

// add counts c into r: the first change it gets is its By, and each later one adds to More, its Where
// kept in Also up to alsoMax.
func add(r *Result, c Change, shared string) {
	if r.Shared == "" {
		r.By, r.Shared = c, shared
		return
	}
	r.More++
	if len(r.Also) < alsoMax {
		r.Also = append(r.Also, c.Where)
	}
}

// sharedRef is a ref of a whose number b names too: the first one either names as a PR, so a shared
// PR is never hidden by a shared issue named before it, else the first one.
func sharedRef(a, b []ref) (ref, bool) {
	var first ref
	found := false
	for _, x := range a {
		for _, y := range b {
			if x.num != y.num {
				continue
			}
			x.pull = x.pull || y.pull
			if x.pull {
				return x, true
			}
			if !found {
				first, found = x, true
			}
		}
	}
	return first, found
}

// sharedTerm is the first term of a that b holds too.
func sharedTerm(a, b []string) (string, bool) {
	for _, t := range a {
		if slices.Contains(b, t) {
			return t, true
		}
	}
	return "", false
}

// Tally is how many results have each verdict.
type Tally struct {
	Covered, Unclear, Check, StillNeeded int
}

// Counts is how many results have each verdict.
func Counts(results []Result) Tally {
	var t Tally
	for _, r := range results {
		switch r.Verdict {
		case Covered:
			t.Covered++
		case Unclear:
			t.Unclear++
		case Check:
			t.Check++
		case StillNeeded:
			t.StillNeeded++
		}
	}
	return t
}

// The first and last lines of the report. upgrade_detach_whats_new (bin/lib/lifecycle.sh) finds the
// block in an upgrade's log by them.
const (
	ReportHeader = "Lead notes on swarm-dev, "
	ReportFooter = "Lead notes: "
)

// lineMax is how many characters of a line, or of a change, a report line shows.
const lineMax = 120

// Report is what Write prints the results against.
type Report struct {
	Version string   // the installed version
	From    string   // the version the release notes start from; "" with no release notes
	Since   string   // the older version whose docs the check lines were found against; "" for none named
	OldDocs bool     // whether this machine held Since's install, so its docs could be compared
	Skipped int      // the memory notes read that name no swarm-dev word
	IDsOnly bool     // name each note or line by its id alone, so no note's text is printed
	Scripts []Script // the lead's scripts, each with the job it does or none, in the order they were found
}

// Write writes the report: a header line, one line per result (covered, then unclear, then check,
// then still needed, each in the results' order), one line per script in rep.Scripts, and a last line with the
// counts and the commands that act on one. A note's text is shown only on the user's own terminal: the report goes to stdout.
func Write(w io.Writer, rep Report, results []Result) error {
	var b strings.Builder
	b.WriteString(ReportHeader + "read on this machine against " + rep.Version)
	if rep.From != "" {
		b.WriteString(" and the release notes since " + rep.From)
	} else {
		b.WriteString("'s docs alone (no release notes were given)")
	}
	b.WriteString(sinceNote(rep) + ":\n")
	for _, v := range []Verdict{Covered, Unclear, Check, StillNeeded} {
		for _, r := range results {
			if r.Verdict == v {
				b.WriteString(resultLine(r, rep.IDsOnly) + "\n")
			}
		}
	}
	for _, sc := range rep.Scripts {
		b.WriteString(scriptLine(sc) + "\n")
	}
	t := Counts(results)
	fmt.Fprintf(&b, "%s%d covered, %d unclear, %d to check, %d still needed, of %d that name swarm-dev (memory notes left out, with no swarm-dev word: %d). "+
		"%s%sDelete a covered one: swarm.sh _scar-review delete <id>. Draft an issue for a still-needed one: swarm.sh _scar-review issue <id>.\n",
		ReportFooter, t.Covered, t.Unclear, t.Check, t.StillNeeded, len(results), rep.Skipped, scriptsNote(rep.Scripts), idsNote(rep.IDsOnly))
	_, err := io.WriteString(w, b.String())
	return err
}

// sinceNote is what the header says of the check lines: which version's docs they were found
// against, or why there are none, so a report with none never reads as one where no note matched.
func sinceNote(rep Report) string {
	switch {
	case rep.Since == "":
		return "; no check lines, as no older version was named (--since <version>)"
	case !rep.OldDocs:
		return "; no check lines, as this machine holds no install of " + rep.Since + " to find the docs lines that changed"
	}
	return "; check lines name the docs lines changed since " + rep.Since
}

// idsNote is what the last line says of a report that shows ids alone: where to see each one's text.
func idsNote(idsOnly bool) string {
	if idsOnly {
		return "swarm.sh _scar-review shows each one's text. "
	}
	return ""
}

// resultLine is one result as the report shows it, the item named by its id alone with idsOnly.
func resultLine(r Result, idsOnly bool) string {
	head := "  " + string(r.Verdict) + ": " + r.Item.ID
	if !idsOnly {
		head += " " + label(r.Item)
	}
	more := ""
	if r.More > 0 {
		more = " (and " + strconv.Itoa(r.More) + " more)"
	}
	switch r.Verdict {
	case Covered:
		return head + ": by " + r.By.Where + more + ", as both name " + r.Shared + ": " + cut(r.By.Line)
	case Unclear:
		return head + ": may be covered by " + r.By.Where + more + ", as both name " + r.Shared + ": " + cut(r.By.Line)
	case Check:
		where := strings.Join(append([]string{r.By.Where}, r.Also...), ", ")
		if left := r.More - len(r.Also); left > 0 {
			where += " (and " + strconv.Itoa(left) + " more)"
		}
		return head + ": read " + where + ", as both name " + r.Shared + ": " + cut(r.By.Line)
	}
	return head
}

// label is how the report names an item: a note by its name, a line by its text.
func label(it Item) string {
	if it.Source == SourceMemory {
		return "(" + it.Name + ")"
	}
	return `"` + cut(it.Name) + `"`
}

// cut is s on one line, at most lineMax characters, with ... where it was cut.
func cut(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	r := []rune(s)
	if len(r) <= lineMax {
		return s
	}
	return string(r[:lineMax]) + "..."
}

// Find gives the item whose ID is id, and true; or false when none has it.
func Find(items []Item, id string) (Item, bool) {
	for _, it := range items {
		if it.ID == id {
			return it, true
		}
	}
	return Item{}, false
}

// DropLine gives data with its line n (from 1) taken out, the line's own newline with it, and true;
// or data and false when it has no line n.
func DropLine(data []byte, n int) ([]byte, bool) {
	text := string(data)
	start := 0
	for i := 1; i < n; i++ {
		j := strings.IndexByte(text[start:], '\n')
		if j < 0 {
			return data, false
		}
		start += j + 1
	}
	if start >= len(text) {
		return data, false
	}
	end := len(text)
	if j := strings.IndexByte(text[start:], '\n'); j >= 0 {
		end = start + j + 1
	}
	return []byte(text[:start] + text[end:]), true
}

// DropIndex gives index, Claude Code's MEMORY.md, with each line that links file, as "](<file>)",
// taken out, and how many it took out.
func DropIndex(index []byte, file string) ([]byte, int) {
	link := "](" + file + ")"
	var kept []string
	n := 0
	for _, l := range strings.SplitAfter(string(index), "\n") {
		if strings.Contains(l, link) {
			n++
			continue
		}
		kept = append(kept, l)
	}
	return []byte(strings.Join(kept, "")), n
}

// Yes reports whether answer, one line the user typed, is a yes: y or yes in any case.
func Yes(answer string) bool {
	a := strings.ToLower(strings.TrimSpace(answer))
	return a == "y" || a == "yes"
}

// titleMax is the longest name an issue title carries.
const titleMax = 70

// Draft gives the title and body of the issue a still-needed item leads to, against version. The body
// quotes the item whole: the user reads it before anything is filed.
func Draft(it Item, version string) (title, body string) {
	what := "memory note " + it.File
	if it.Source != SourceMemory {
		what = "CLAUDE.md line"
	}
	name := []rune(strings.Join(strings.Fields(it.Name), " "))
	if len(name) > titleMax {
		name = append(name[:titleMax], []rune("...")...)
	}
	title = "A lead still works around this in swarm-dev " + version + ": " + string(name)
	var b strings.Builder
	b.WriteString("A lead running swarm-dev " + version + " keeps this " + what + " to work around a gap that no change in that version covers:\n\n")
	for _, l := range splitLines(it.Text) {
		b.WriteString(strings.TrimRight("> "+l, " ") + "\n")
	}
	b.WriteString("\nOnce swarm-dev closes the gap, the lead can delete the note. `swarm.sh _scar-review` drafted this issue, and the lead reviewed it before filing.\n")
	return title, b.String()
}

// IssueRequest is the JSON body of GitHub's create-issue call for title and body.
func IssueRequest(title, body string) ([]byte, error) {
	b, err := json.Marshal(struct {
		Title string `json:"title"`
		Body  string `json:"body"`
	}{title, body})
	if err != nil {
		return nil, fmt.Errorf("the issue request is not JSON: %w", err)
	}
	return b, nil
}

// IssueURL is the html_url of the create-issue call's answer, or, when it names none, the repo's
// issues page to look in.
func IssueURL(answer []byte, repo string) string {
	var got struct {
		URL string `json:"html_url"`
	}
	if json.Unmarshal(answer, &got) == nil && got.URL != "" {
		return got.URL
	}
	return "an issue on https://github.com/" + repo + "/issues (its answer named no URL)"
}

// pluginRepo is a GitHub repository URL, and the owner/name it names, as bin/lib/merge.sh's
// plugin_repo reads plugin.json's repository.
var pluginRepo = regexp.MustCompile(`github\.com[:/]([\w.-]+/[\w.-]+?)(?:\.git)?/*$`)

// Manifest is what the review reads from the installed plugin.json: its version and repository.
type Manifest struct {
	Version string
	Repo    string // owner/name, lower-cased; "" when the repository names no GitHub repo
}

// ReadManifest reads plugin.json's version and repository (a URL, or an object with a url).
func ReadManifest(data []byte) (Manifest, error) {
	var raw struct {
		Version    string          `json:"version"`
		Repository json.RawMessage `json:"repository"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return Manifest{}, fmt.Errorf("plugin.json is not JSON: %w", err)
	}
	var url string
	if json.Unmarshal(raw.Repository, &url) != nil {
		var obj struct {
			URL string `json:"url"`
		}
		_ = json.Unmarshal(raw.Repository, &obj)
		url = obj.URL
	}
	m := Manifest{Version: raw.Version}
	if g := pluginRepo.FindStringSubmatch(url); g != nil {
		m.Repo = strings.ToLower(g[1])
	}
	return m, nil
}
