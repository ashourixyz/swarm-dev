// Package leadqueue holds the rules of flow's lead_queue section, which says how long items wait on
// the lead. internal/sections/flow_lead_queue.go runs it. It is a port of flow_lead_queue.py, now
// gone, and the line numbers below are that file's.
//
// board.go holds the section's own board reads (flow_lead_queue.py:36-117 and :223-249), each kept
// as the Python has it. They differ from frontmatter.Reader and config.Parse on inputs a board can
// hold: fm takes a key from front matter only, and the config read cuts a comment from any line.
//
// Where the Python raises, the Go returns an error the section prints: a git answer that is not
// UTF-8 gives Python's UnicodeDecodeError text. An unreadable story or epic file gives Go's os error
// text, where Python prints its OSError as [Errno 13] Permission denied: '<path>'.
//
// Four inputs the Go reads differently, none of which swarm.sh gives: an empty HOME, and a ~user
// board_dir, stay unexpanded, where Python reads the password database; a git that runs past
// boardGitBound fails the read, where Python waits for it; and a stories folder that cannot be
// listed gives no slugs, where Python's listdir raises.
package leadqueue

import (
	"fmt"
	"path"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/pytext"
)

const (
	boardConfigFile = ".claude/swarm/config" // the project's config, under the project
	boardStateDir   = ".swarm/board-state"   // where a story's or epic's board-state file lives
	boardDirKey     = "board_dir"            // the config key naming the board
	boardMergeKey   = "merge"                // the config key the waits read a review's entry by
	boardCostsOnKey = "merge_costs"          // the config key that lifts a money story's review wait
	boardDirDefault = "docs"                 // the board with no board_dir set
	boardHome       = "HOME"                 // the variable ~ expands from
	boardStories    = "stories"
	boardEpics      = "epics"
	boardSuffix     = ".md"
	boardFrontMark  = "---"    // front matter's first line starts with it
	boardFrontEnd   = "\n---"  // front matter ends at its first one
	boardCostsKey   = "costs:" // the story key CostsMoney reads
	boardBase       = "@base"  // a board-state key's suffix for the file's value it was set over
	boardNone       = "none"   // the costs value that is no money
	boardKept       = "kept"   // StillWaiting's what for a kept item
	boardReview     = "review"
	boardReady      = "ready"
	boardBlocked    = "blocked"
	boardLeadKind   = "lead"
	boardGitBound   = 60 * time.Second // how long one git read may run
)

// Board is the project's board, as the Python's globals project and board hold it, and story_text's
// cache.
type Board struct {
	store   iface.Store
	repo    iface.Repo
	project string
	dir     string
	merge   string
	costsOn string
	texts   map[string]boardText
}

// BoardCosts is what CostsMoney reads for a story's costs.
type BoardCosts int

const (
	BoardCostsNone    BoardCosts = iota // no costs: value, none in any case, or an epic
	BoardCostsMoney                     // any other value, read from the story's text
	BoardCostsUnknown                   // a story neither the board nor git has
)

// boardText is one cached StoryText answer: ok is false where Python's story_text gives None.
type boardText struct {
	text string
	ok   bool
}

// NewBoard is the board events (events.tsv's absolute path) names: the project is the folder above
// events' folder, as dirname(dirname(abspath(events))) gives it, and the board is the config's
// board_dir under it (docs with none), a leading ~ expanded from HOME as getenv gives it. A config
// that cannot be read sets nothing.
func NewBoard(st iface.Store, repo iface.Repo, events string, getenv func(string) string) *Board {
	project := boardDirname(boardDirname(boardNormpath(events)))
	cfg := map[string]string{}
	if raw, err := st.ReadFile(boardJoin(project, boardConfigFile)); err == nil {
		cfg = boardConfigValues(raw)
	}
	dir, ok := cfg[boardDirKey]
	if !ok {
		dir = boardDirDefault
	}
	return &Board{
		store:   st,
		repo:    repo,
		project: project,
		dir:     boardJoin(project, boardExpandUser(dir, getenv(boardHome))),
		merge:   cfg[boardMergeKey],
		costsOn: cfg[boardCostsOnKey],
		texts:   map[string]boardText{},
	}
}

// Project is the project folder, as the Python's project holds it.
func (b *Board) Project() string { return b.project }

// Dir is the board folder, as the Python's board holds it.
func (b *Board) Dir() string { return b.dir }

// Merge is the config's merge value, as the Python's cfg.get("merge") reads it: "" when unset.
func (b *Board) Merge() string { return b.merge }

// MergeCosts is the config's merge_costs value, read as Merge reads merge: "" when unset, and a
// later line wins.
func (b *Board) MergeCosts() string { return b.costsOn }

// boardConfigValues is each loose `key = value` line of a config file read in text mode with errors
// ignored: a # cuts the rest of any line, the key is [a-z_]+, and space round the key, the = and the
// value is Python's \s. A later line for a key wins.
func boardConfigValues(raw []byte) map[string]string {
	cfg := map[string]string{}
	for _, line := range pytext.Lines(pytext.Text(raw, pytext.DecodeIgnore)) {
		line, _, _ = strings.Cut(line, "#")
		rest := strings.TrimLeftFunc(line, boardSpace)
		n := strings.IndexFunc(rest, func(r rune) bool { return (r < 'a' || r > 'z') && r != '_' })
		if n < 0 {
			n = len(rest)
		}
		if n == 0 {
			continue
		}
		value, ok := strings.CutPrefix(strings.TrimLeftFunc(rest[n:], boardSpace), "=")
		if ok {
			cfg[rest[:n]] = strings.TrimFunc(value, boardSpace)
		}
	}
	return cfg
}

// boardItem is the live board file of a story or epic, a story first, and its board-state file,
// as the Python's item gives them; ok is false with neither file.
func (b *Board) boardItem(slug string) (file, state string, ok bool) {
	for _, d := range []string{boardStories, boardEpics} {
		if f := boardJoin(b.dir, d, slug+boardSuffix); b.store.IsFile(f) {
			return f, boardJoin(b.project, boardStateDir, d, slug), true
		}
	}
	return "", "", false
}

// boardFM is board.sh's fm as the Python's fm reads it: the file's own value for key from its
// front matter only, its trailing CRs cut, unless the board-state file has key and either no
// key@base or one equal to the file's own value. A state file that cannot be read is none.
func (b *Board) boardFM(file, state, key string) (string, error) {
	raw, err := b.store.ReadFile(file)
	if err != nil {
		return "", err
	}
	own, _ := boardLineValue(boardFront(pytext.Text(raw, pytext.DecodeIgnore)), key)
	own = strings.TrimRight(own, "\r")
	sraw, err := b.store.ReadFile(state)
	if err != nil {
		return own, nil
	}
	s := pytext.Text(sraw, pytext.DecodeIgnore)
	v, found := boardLineValue(s, key)
	base, based := boardLineValue(s, key+boardBase)
	if found && (!based || base == own) {
		return v, nil
	}
	return own, nil
}

// boardField is one key a boardFields read sets, and where its value goes.
type boardField struct {
	key string
	to  *string
}

// boardFields is boardFM for each field in turn, as the Python's tuple of fm calls reads them all,
// stopping at the first error.
func (b *Board) boardFields(file, state string, fields ...boardField) error {
	for _, f := range fields {
		v, err := b.boardFM(file, state, f.key)
		if err != nil {
			return err
		}
		*f.to = v
	}
	return nil
}

// StillWaiting is still_waiting: whether slug's item still waits on the lead. A kept one (what
// "kept") waits while its story is in review with kept set; any other while in review, held, or
// ready as a lead story escalated from a build. A slug with no board file waits for nothing.
func (b *Board) StillWaiting(slug, what string) (bool, error) {
	f, state, ok := b.boardItem(slug)
	if !ok {
		return false, nil
	}
	var status, kind, held, esc, kept string
	err := b.boardFields(f, state, boardField{"status", &status}, boardField{"kind", &kind},
		boardField{"held_for", &held}, boardField{"escalated_from", &esc}, boardField{boardKept, &kept})
	if err != nil {
		return false, err
	}
	if what == boardKept {
		return status == boardReview && kept != "", nil
	}
	return status == boardReview || held != "" || (status == boardReady && kind == boardLeadKind && esc != ""), nil
}

// BlockedNow is blocked_now: whether slug's story or epic is blocked now, and with heldBy also
// names a held_by.
func (b *Board) BlockedNow(slug string, heldBy bool) (bool, error) {
	f, state, ok := b.boardItem(slug)
	if !ok {
		return false, nil
	}
	status, err := b.boardFM(f, state, "status")
	if err != nil || status != boardBlocked {
		return false, err
	}
	if !heldBy {
		return true, nil
	}
	by, err := b.boardFM(f, state, "held_by")
	return by != "", err
}

// boardStory is slug's live story file and its board-state file, and whether the story file is there.
func (b *Board) boardStory(slug string) (file, state string, ok bool) {
	file = boardJoin(b.dir, boardStories, slug+boardSuffix)
	return file, boardJoin(b.project, boardStateDir, boardStories, slug), b.store.IsFile(file)
}

// AlertWaiting is alert_waiting: whether slug's story is ready, not held, and of no kind or one of
// kinds (the agent kinds the caller reads from the environment).
func (b *Board) AlertWaiting(slug string, kinds []string) (bool, error) {
	f, state, ok := b.boardStory(slug)
	if !ok {
		return false, nil
	}
	var status, kind, held string
	err := b.boardFields(f, state, boardField{"status", &status}, boardField{"kind", &kind}, boardField{"held_for", &held})
	if err != nil {
		return false, err
	}
	return status == boardReady && held == "" && (kind == "" || slices.Contains(kinds, kind)), nil
}

// StoryEpic is story_epic: slug's story's epic, or "" with no story file.
func (b *Board) StoryEpic(slug string) (string, error) {
	f, state, ok := b.boardStory(slug)
	if !ok {
		return "", nil
	}
	return b.boardFM(f, state, "epic")
}

// Stories is the slug of each name in the board's stories folder that ends .md, dot names too, as
// os.listdir lists them, sorted.
func (b *Board) Stories() ([]string, error) {
	dir := boardJoin(b.dir, boardStories)
	var slugs []string
	for _, pattern := range []string{"*", ".*"} { // Glob skips a dot name unless the pattern starts with a dot
		paths, err := b.store.Glob(dir, pattern)
		if err != nil {
			return nil, err
		}
		for _, p := range paths {
			if slug, ok := strings.CutSuffix(p[strings.LastIndex(p, "/")+1:], boardSuffix); ok {
				slugs = append(slugs, slug)
			}
		}
	}
	slices.Sort(slugs)
	return slugs, nil
}

// boardGit is the Python's git: git -C <board> args, its stdout and ok when it exits 0. Both streams
// are decoded as text=True decodes them, so output that is not UTF-8 fails with Python's
// UnicodeDecodeError text, stdout's first.
func (b *Board) boardGit(args ...string) (string, bool, error) {
	got, err := b.repo.Run(iface.GitCall{Dir: b.dir, Bound: boardGitBound, Args: args})
	if err != nil {
		return "", false, err
	}
	if got.TimedOut {
		return "", false, fmt.Errorf("git %s ran past %s", strings.Join(args, " "), boardGitBound)
	}
	out, err := pytext.Strict([]byte(got.Stdout))
	if err != nil {
		return "", false, err
	}
	if _, err := pytext.Strict([]byte(got.Stderr)); err != nil {
		return "", false, err
	}
	return out, got.Code == 0, nil
}

// boardGitLine is the stripped stdout of a git that exited 0, or "" for one that did not, as the
// Python's (git(...) or "").strip() gives it.
func (b *Board) boardGitLine(args ...string) (string, error) {
	out, ok, err := b.boardGit(args...)
	if err != nil || !ok {
		return "", err
	}
	return strings.TrimFunc(out, boardSpace), nil
}

// StoryText is story_text: slug's story file read in text mode with errors ignored; or, once it is
// off the board, its text in the commit before the one that deleted it, or HEAD's. ok is false
// where neither has it. Each answer is kept for the Board's life, as lru_cache keeps it; an error
// is not kept.
func (b *Board) StoryText(slug string) (string, bool, error) {
	if got, ok := b.texts[slug]; ok {
		return got.text, got.ok, nil
	}
	got, err := b.boardStoryText(slug)
	if err != nil {
		return "", false, err
	}
	b.texts[slug] = got
	return got.text, got.ok, nil
}

func (b *Board) boardStoryText(slug string) (boardText, error) {
	if f, _, ok := b.boardStory(slug); ok {
		raw, err := b.store.ReadFile(f)
		if err != nil {
			return boardText{}, err
		}
		return boardText{text: pytext.Text(raw, pytext.DecodeIgnore), ok: true}, nil
	}
	rel := "./" + boardStories + "/" + slug + boardSuffix
	c, err := b.boardGitLine("log", "--diff-filter=D", "-1", "--format=%H", "--", rel)
	if err != nil {
		return boardText{}, err
	}
	spec := "HEAD:" + rel
	if c != "" {
		spec = c + "^:" + rel
	}
	out, ok, err := b.boardGit("show", spec)
	if err != nil || !ok {
		return boardText{}, err
	}
	return boardText{text: out, ok: true}, nil
}

// IsEpic is is_epic: whether slug's epic file is on the board, or any commit touched it.
func (b *Board) IsEpic(slug string) (bool, error) {
	f := "./" + boardEpics + "/" + slug + boardSuffix
	if b.store.IsFile(boardJoin(b.dir, f)) {
		return true, nil
	}
	c, err := b.boardGitLine("log", "-1", "--format=%H", "--", f)
	return c != "", err
}

// CostsMoney is costs_money, as board.sh's costs_value and costs_money read a story: its front
// matter's first costs: value, with a block list's lines after it joined; comments, quotes,
// brackets, commas, dashes and Python's \s gone; anything but empty or none, in any case, is
// BoardCostsMoney. A story StoryText cannot read is BoardCostsUnknown, which the waits count as
// money whatever merge_costs says (it fails closed), unless slug is an epic, whose costs: is
// ignored.
func (b *Board) CostsMoney(slug string) (BoardCosts, error) {
	text, ok, err := b.StoryText(slug)
	if err != nil {
		return BoardCostsNone, err
	}
	if !ok {
		epic, err := b.IsEpic(slug)
		if err != nil || epic {
			return BoardCostsNone, err
		}
		return BoardCostsUnknown, nil
	}
	v := strings.Map(func(r rune) rune {
		if boardSpace(r) || strings.ContainsRune(`[]"',-`, r) {
			return -1
		}
		return r
	}, boardCosts(boardFront(text)))
	// No code point but N, O and E lowers to a string of n, o and e (python3 3.14.7, every code
	// point), so an ASCII fold is Python's lower() here.
	if v == "" || strings.EqualFold(v, boardNone) {
		return BoardCostsNone, nil
	}
	return BoardCostsMoney, nil
}

// boardCosts is the costs value the Python's loop builds: the first costs: line's value up to a #,
// then, while blank and comment lines are skipped, each line that starts with Python's \s or a
// dash, up to a #. A front with no costs: gives "".
func boardCosts(front string) string {
	var v strings.Builder
	found, on := false, false
	for _, line := range boardSplitlines(front) {
		if on {
			rest := strings.TrimLeftFunc(line, boardSpace)
			if rest == "" || strings.HasPrefix(rest, "#") {
				continue
			}
			if r, _ := utf8.DecodeRuneInString(line); boardSpace(r) || r == '-' {
				head, _, _ := strings.Cut(line, "#")
				v.WriteString(head)
				continue
			}
		}
		on = false
		if value, ok := strings.CutPrefix(line, boardCostsKey); ok && !found {
			head, _, _ := strings.Cut(value, "#")
			v.WriteString(head)
			found, on = true, true
		}
	}
	return v.String()
}

// boardFront is the Python's front: text up to its first \n---, for a text that starts ---; else "".
func boardFront(text string) string {
	if !strings.HasPrefix(text, boardFrontMark) {
		return ""
	}
	front, _, _ := strings.Cut(text, boardFrontEnd)
	return front
}

// boardLineValue is the first line of text that starts key:, past the spaces after the colon, as
// re.search(rf"^{key}: *(.*)$", text, re.M) gives its group; found is false with none.
func boardLineValue(text, key string) (value string, found bool) {
	for _, line := range strings.Split(text, "\n") {
		if rest, ok := strings.CutPrefix(line, key+":"); ok {
			return strings.TrimLeft(rest, " "), true
		}
	}
	return "", false
}

// boardSpace is Python's \s and str.isspace: Go's unicode.IsSpace and U+001C to U+001F.
func boardSpace(r rune) bool {
	return unicode.IsSpace(r) || r >= '\x1c' && r <= '\x1f'
}

// boardLineBreaks are the breaks Python's str.splitlines splits at; \r\n is one break.
const boardLineBreaks = "\n\r\v\f\x1c\x1d\x1e\u0085\u2028\u2029"

// boardSplitlines is Python's str.splitlines(): s cut at each line break, with no empty line after
// a last break.
func boardSplitlines(s string) []string {
	var lines []string
	start := 0
	for i := 0; i < len(s); {
		r, w := utf8.DecodeRuneInString(s[i:])
		if !strings.ContainsRune(boardLineBreaks, r) {
			i += w
			continue
		}
		lines = append(lines, s[start:i])
		i += w
		if r == '\r' && i < len(s) && s[i] == '\n' {
			i++
		}
		start = i
	}
	if start < len(s) {
		lines = append(lines, s[start:])
	}
	return lines
}

// boardJoin is os.path.join: each part after the last, or alone when it is absolute, with a slash
// added only after a part that does not end in one. Unlike path.Join, it cleans nothing.
func boardJoin(first string, rest ...string) string {
	p := first
	for _, part := range rest {
		switch {
		case strings.HasPrefix(part, "/"):
			p = part
		case p == "" || strings.HasSuffix(p, "/"):
			p += part
		default:
			p += "/" + part
		}
	}
	return p
}

// boardDirname is os.path.dirname: p up to its last slash, with the slashes it ends with dropped
// unless it is all slashes.
func boardDirname(p string) string {
	head := p[:strings.LastIndex(p, "/")+1]
	if strings.Trim(head, "/") != "" {
		head = strings.TrimRight(head, "/")
	}
	return head
}

// boardNormpath is os.path.normpath for an absolute path: path.Clean, which differs from it only in
// turning a leading // (and not ///) into /.
func boardNormpath(p string) string {
	clean := path.Clean(p)
	if strings.HasPrefix(p, "//") && !strings.HasPrefix(p, "///") {
		return "/" + clean
	}
	return clean
}

// boardExpandUser is os.path.expanduser for a ~ or ~/ path, from home. A ~user path, and a ~ path
// with home empty, stay as they are: Python reads the password database for those (for HOME unset),
// and a rules package reads no file.
func boardExpandUser(p, home string) string {
	if !strings.HasPrefix(p, "~") {
		return p
	}
	end := len(p)
	if i := strings.Index(p[1:], "/"); i >= 0 {
		end = i + 1
	}
	if end != 1 || home == "" {
		return p
	}
	if expanded := strings.TrimRight(home, "/") + p[end:]; expanded != "" {
		return expanded
	}
	return "/"
}
