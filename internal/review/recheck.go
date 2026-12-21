package review

import (
	"strconv"
	"strings"
)

// The rules of review-agent --recheck, the wording recheck, as bin/lib/build.sh's recheck_named,
// recheck_hunks and the ## Handled by the review agent reader in review_recheck give them. Each reads
// text the caller passes (the round's findings file, the `git diff -U0` text) and returns, for a
// refusal, the awk's line; "" is a pass. The matchers are written by hand, as the awk's regexes match
// them (leftmost, then longest), over bytes: every byte a pattern names is ASCII, or the dash's own.

// recheckSpace is the bytes awk's [:space:] holds in the C locale.
const recheckSpace = " \t\n\v\f\r"

// The dashes a cite's range may take after its line, besides a hyphen: an en dash and an em dash.
const (
	recheckEnDash = "–"
	recheckEmDash = "—"
)

// The section headings the recheck reads.
const (
	recheckHeading  = "## "
	recheckFindings = "## Findings"
	recheckHandled  = "## Handled by the review agent"
)

// RecheckNamed is recheck_named: "" when the ## Findings section of findings, the bytes of the file
// the refusal names as file, names each of points (each a file:line, as review_recheck checks them),
// every finding there (each non-blank line) cites one, and every cite is a point; else the refusal.
// A cite is a run of [A-Za-z0-9_./-] then :<line> and an optional -<line>, after every worktree+"/"
// is dropped from the finding. A cite with lines listed or ranged right after it (3,8 3/8 3–8 3—8)
// refuses, and so does a bare :<line> left in the finding, as a time's 10:30 does.
func RecheckNamed(findings []byte, file, worktree string, points []string) string {
	given := map[string]int{}
	for i, p := range points {
		given[p] = i // a point given twice keeps its last place, as the awk's array does
	}
	seen := make([]bool, len(points))
	var miss, missed, left string
	in := false
	for _, line := range recheckLines(findings) {
		if strings.HasPrefix(line, recheckHeading) {
			in = strings.HasPrefix(line, recheckFindings)
			continue
		}
		if !in || recheckBlank(line) {
			continue
		}
		hits, m := recheckCites(recheckStrip(line, worktree+"/"), given)
		for _, i := range hits {
			seen[i] = true
		}
		if m != "" && miss == "" {
			miss, missed = m, line
		}
		if len(hits) == 0 && left == "" {
			left = line
		}
	}
	return recheckNamedWhy(points, seen, file, miss, missed, left)
}

// recheckNamedWhy is recheck_named's END: the first point no finding cites, else the first cite no
// point matches, else the first finding that cites no point; "" when there is none.
func recheckNamedWhy(points []string, seen []bool, file, miss, missed, left string) string {
	for i, p := range points {
		if !seen[i] {
			return p + " is no point the ## Findings of " + file + " name"
		}
	}
	if miss != "" {
		return "the ## Findings of " + file + " cite " + miss + ", which is no point given, so a pass would drop it: " + missed
	}
	if left != "" {
		return "the ## Findings of " + file + " hold a finding that names no point given, which a pass would drop: " + left
	}
	return ""
}

// recheckCites reads one finding, s: the places in given of the points it cites, and its first cite
// that is no point (with the lines listed or ranged after it), else a bare :<line> left in it, else "".
func recheckCites(s string, given map[string]int) (hits []int, miss string) {
	var rest strings.Builder
	for {
		at, end, ok := recheckCite(s)
		if !ok {
			break
		}
		c := s[at:end]
		rest.WriteString(s[:at] + " ")
		s = s[end:]
		more := recheckMore(s)
		s = s[len(more):]
		i, isPoint := given[c]
		if isPoint {
			hits = append(hits, i)
		}
		if (!isPoint || more != "") && miss == "" {
			miss = c + more
		}
	}
	if miss == "" {
		miss = recheckBare(rest.String() + s)
	}
	return hits, miss
}

// recheckCite finds the awk's /[A-Za-z0-9_.\/-]+:[0-9]+(-[0-9]+)?/ in s: where its leftmost, longest
// match starts and ends. A run of path bytes can only end at the colon, so the match starts at the
// first whole run that one follows.
func recheckCite(s string) (at, end int, ok bool) {
	for i := 0; i < len(s); {
		if !recheckPathByte(s[i]) {
			i++
			continue
		}
		j := i
		for j < len(s) && recheckPathByte(s[j]) {
			j++
		}
		if j+1 < len(s) && s[j] == ':' && recheckDigit(s[j+1]) {
			end = recheckDigits(s, j+1)
			if end+1 < len(s) && s[end] == '-' && recheckDigit(s[end+1]) {
				end = recheckDigits(s, end+1)
			}
			return i, end, true
		}
		i = j
	}
	return 0, 0, false
}

// recheckMore is the lines listed or ranged at the start of s, right after a cite: a , or / and a
// line, or an en or em dash and a line; else "".
func recheckMore(s string) string {
	if len(s) > 1 && (s[0] == ',' || s[0] == '/') && recheckDigit(s[1]) {
		return s[:recheckDigits(s, 1)]
	}
	for _, dash := range []string{recheckEnDash, recheckEmDash} {
		if n := len(dash); strings.HasPrefix(s, dash) && len(s) > n && recheckDigit(s[n]) {
			return s[:recheckDigits(s, n)]
		}
	}
	return ""
}

// recheckBare is the first :<line> in s, the awk's /:[0-9]+/, else "".
func recheckBare(s string) string {
	for i := 0; i+1 < len(s); i++ {
		if s[i] == ':' && recheckDigit(s[i+1]) {
			return s[i:recheckDigits(s, i+1)]
		}
	}
	return ""
}

// recheckStrip drops wt from s again and again, leftmost first, until none is left, as the awk's
// index loop does, so a drop that joins a new wt drops that too.
func recheckStrip(s, wt string) string {
	for k := strings.Index(s, wt); k >= 0; k = strings.Index(s, wt) {
		s = s[:k] + s[k+len(wt):]
	}
	return s
}

// recheckPathByte reports whether b is in the cite's path class, [A-Za-z0-9_./-].
func recheckPathByte(b byte) bool {
	return recheckDigit(b) || b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || strings.IndexByte("_./-", b) >= 0
}

// recheckDigit reports whether b is an ASCII digit.
func recheckDigit(b byte) bool { return b >= '0' && b <= '9' }

// recheckDigits is where the run of digits from s[i] ends.
func recheckDigits(s string, i int) int {
	for i < len(s) && recheckDigit(s[i]) {
		i++
	}
	return i
}

// recheckBlank reports whether line holds no byte outside [:space:].
func recheckBlank(line string) bool { return strings.Trim(line, recheckSpace) == "" }

// recheckLines splits b into awk's records: at each \n, with no record after a last \n.
func recheckLines(b []byte) []string {
	if len(b) == 0 {
		return nil
	}
	return strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
}

// RecheckHunks is recheck_hunks over diff, the `git diff -U0` text from the old head to the new one:
// "" when it rewrites each of points (each a file:line, its line as at the old head) and nothing
// else, else the refusal. Every old line a hunk changes must be named, no hunk may add more lines
// than it removes, and each file must be named with only ---, +++ and index lines before its hunks,
// so an added, deleted, renamed (git's --no-renames shows it as both), mode-changed or binary file
// refuses. A diff with no file refuses as changing nothing, and so does a named line left unchanged.
func RecheckHunks(diff []byte, points []string) string {
	h := recheckHunk{want: map[string]map[string]bool{}, changed: map[string]bool{}}
	keys := make([]string, len(points))
	for i, p := range points {
		f, n := recheckPoint(p)
		keys[i] = f + ":" + n
		if h.want[f] == nil {
			h.want[f] = map[string]bool{}
		}
		h.want[f][n] = true
	}
	for _, line := range recheckLines(diff) {
		if why := h.line(line); why != "" {
			return why
		}
	}
	if why := h.headerDone(); why != "" {
		return why
	}
	if h.files == 0 {
		return "changes nothing"
	}
	for i, k := range keys {
		if !h.changed[k] {
			return "does not change " + points[i] + ", a named point"
		}
	}
	return ""
}

// recheckHunk is recheck_hunks' awk state as it reads the diff.
type recheckHunk struct {
	want    map[string]map[string]bool // each named file's named lines
	changed map[string]bool            // each file:line a hunk changed
	st      string                     // "" before the first file, then one of the recheckSt states
	file    string                     // the file the headers name, "" when they do not agree
	name    string                     // the diff --git line past its "diff --git "
	files   int                        // the diff --git lines read
	rem     int                        // the - and + lines left in the hunk's body
}

// The states recheckHunk.st moves through: a file's headers, its hunks' headers, a hunk's body.
const (
	recheckStHead  = "head"
	recheckStHunks = "hunks"
	recheckStBody  = "body"
)

// The diff's line kinds, by their start.
const (
	recheckDiffGit = "diff --git "
	recheckOld     = "--- "
	recheckNew     = "+++ "
	recheckIndex   = "index "
	recheckAt      = "@@ "
	recheckOldNull = "--- /dev/null"
	recheckNewNull = "+++ /dev/null"
	recheckSidePre = len("--- a/") // a --- or +++ line's prefix before its path
)

// line reads one line of the diff, in the awk's rule order: the refusal it makes, else "".
func (h *recheckHunk) line(line string) string {
	switch {
	case h.st == recheckStBody && (strings.HasPrefix(line, "-") || strings.HasPrefix(line, "+")):
		if h.rem--; h.rem == 0 {
			h.st = recheckStHunks
		}
	case strings.HasPrefix(line, `\`) && h.st != recheckStHead: // \ No newline at end of file
	case strings.HasPrefix(line, recheckDiffGit):
		if why := h.headerDone(); why != "" {
			return why
		}
		h.st, h.file, h.name = recheckStHead, "", line[len(recheckDiffGit):]
		h.files++
	case h.st == recheckStHead && strings.HasPrefix(line, recheckOld):
		if line != recheckOldNull {
			h.file = recheckFrom(line, recheckSidePre)
		}
	case h.st == recheckStHead && strings.HasPrefix(line, recheckNew):
		if line != recheckNewNull && h.file != recheckFrom(line, recheckSidePre) {
			h.file = ""
		}
	case h.st == recheckStHead && strings.HasPrefix(line, recheckIndex):
	case strings.HasPrefix(line, recheckAt):
		return h.hunk(line)
	case h.st == recheckStHead:
		return "changes more than lines of " + h.name + " (" + line + ")"
	default:
		return "has a line recheck cannot read: " + line
	}
	return ""
}

// headerDone is the awk's header_done: once a file's headers are read, the file must be named.
func (h *recheckHunk) headerDone() string {
	if _, named := h.want[h.file]; h.st != recheckStHead || named {
		return ""
	}
	name := h.file
	if name == "" {
		name = h.name
	}
	return "changes " + name + ", which no file:line point names"
}

// hunk reads a hunk's @@ line: it may add no more lines than it removes, and each old line it
// changes must be named (git joins adjacent edits into one hunk).
func (h *recheckHunk) hunk(line string) string {
	if why := h.headerDone(); why != "" {
		return why
	}
	h.st = recheckStHunks
	f := recheckFields(line)
	lo, cnt := recheckRange(f, 1, "-")
	_, nc := recheckRange(f, 2, "+")
	h.rem = cnt + nc
	if nc > cnt {
		return "adds " + strconv.Itoa(nc-cnt) + " line(s) to " + h.file + " at line " + strconv.Itoa(lo) + ", more than it removes"
	}
	for k := lo; k < lo+cnt; k++ {
		if !h.want[h.file][strconv.Itoa(k)] {
			return "changes " + h.file + " at line " + strconv.Itoa(k) + ", which no file:line point names"
		}
		h.changed[h.file+":"+strconv.Itoa(k)] = true
	}
	if h.rem > 0 {
		h.st = recheckStBody
	}
	return ""
}

// recheckRange reads field i of an @@ line, past one leading sign: its start and its count, 1 when
// it gives none, as the awk's split on "," and +0 read them.
func recheckRange(f []string, i int, sign string) (start, count int) {
	s := ""
	if i < len(f) {
		s = strings.TrimPrefix(f[i], sign)
	}
	if s == "" {
		return 0, 1
	}
	a := strings.Split(s, ",")
	if len(a) == 1 {
		return recheckNum(a[0]), 1
	}
	return recheckNum(a[0]), recheckNum(a[1])
}

// recheckNum is awk's s+0 over the forms git writes: a sign and the digits it starts with, else 0.
// ponytail: no exponent, hex or overflow as strtod reads them; git's @@ lines hold none.
func recheckNum(s string) int {
	end := 0
	if end < len(s) && (s[0] == '-' || s[0] == '+') {
		end++
	}
	end = recheckDigits(s, end)
	n, err := strconv.Atoi(s[:end])
	if err != nil {
		return 0
	}
	return n
}

// recheckPoint splits a point as the awk's BEGIN does: the file before its last :<digits>, and its
// line as a number reads, so 03 is 3; a point with no :<digits> is its whole self at line 0.
// ponytail: a line past int64 prints as awk never would; review_recheck's points are real lines.
func recheckPoint(p string) (file, line string) {
	k := strings.LastIndexByte(p, ':')
	if k < 0 || k+1 == len(p) || recheckDigits(p, k+1) != len(p) {
		return p, "0"
	}
	return p[:k], strconv.Itoa(recheckNum(p[k+1:]))
}

// recheckFields splits s as awk's default field splitting does: at runs of spaces, tabs and \n.
func recheckFields(s string) []string {
	return strings.FieldsFunc(s, func(r rune) bool { return r == ' ' || r == '\t' || r == '\n' })
}

// recheckFrom is awk's substr(s, n+1): s past its first n bytes, "" when it is shorter.
func recheckFrom(s string, n int) string {
	if len(s) < n {
		return ""
	}
	return s[n:]
}

// The ## Handled by the review agent section's lines that hold no point: none, None. or - none, by
// the awk's tolower($0) !~ /^[-* ]*none\.?$/.
const (
	recheckNoneLead = "-* "
	recheckNone     = "none"
)

// recheckShortSHA is how many characters of the old head the carried line names, ${old:0:7}.
const recheckShortSHA = 7

// RecheckHandled is the pass's ## Handled by the review agent section from round, the round file's
// bytes: "None." when that section holds no line but blanks and none lines, else those lines under
// a line that names old, the head that round reviewed, as review_recheck carries them.
func RecheckHandled(round []byte, old string) string {
	var kept []string
	in := false
	for _, line := range recheckLines(round) {
		if strings.HasPrefix(line, recheckHeading) {
			in = strings.HasPrefix(line, recheckHandled)
			continue
		}
		if in && !recheckBlank(line) && !recheckIsNone(line) {
			kept = append(kept, line)
		}
	}
	if len(kept) == 0 {
		return "None."
	}
	if len(old) > recheckShortSHA {
		old = old[:recheckShortSHA]
	}
	return "Carried from the round on " + old + ", each logged and rebutted then:\n" + strings.Join(kept, "\n")
}

// recheckIsNone reports whether line, lowered as awk's tolower does (ASCII only), is a none line.
func recheckIsNone(line string) bool {
	b := []byte(line)
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + 'a' - 'A'
		}
	}
	rest := strings.TrimLeft(string(b), recheckNoneLead)
	return rest == recheckNone || rest == recheckNone+"."
}
