package fixmain

// reds.go is bin/lib/merge.sh's key_reds, red_mains, main_red, retire_fixes, fix_ancestry,
// fix_unstarted, fix_movable, fix_open and fix_superseded, rule for rule: which bases events.tsv says
// are red, and which of their fix-main stories a newer red's fix covers. cmd/swarm/fix_main.go
// runs it, all but MainRed, which nothing runs yet.
//
// An events.tsv that is not there holds no red. One that is there and cannot be read is an error,
// given beside what bash went on with: no line. An error beside a yes or no is a read that failed, and
// the answer is the one bash gives then.

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/base"
	"github.com/redscaresu/swarm-dev/internal/eventsoutcome"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/hold"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

const (
	redsAncestryWait = 30 * time.Second // ANCESTRY_WAIT

	redsGreen      = "main-green"                  // the event that clears a base's red
	redsFixMain    = "fix-main"                    // the event a retired fix logs
	redsRetired    = "retired: "                   // starts its outcome, and RetireFixes' line
	redsSuperseded = "superseded by " + Prefix     // the why of a fix a newer red covers, then that red's short sha
	redsShortLen   = 7                             // a short sha's length
	redsReady      = "ready"                       // a fix-main story's status until its PR merges
	redsCommit     = "commit"                      // git's type for a commit
	redsBatch      = "%(objectname) %(objecttype)" // cat-file's line for each object
	redsNamed      = 3                             // the words of a main-green's outcome that names its red
	redsColumns    = 3                             // the columns of a row that names a command and a target
)

// ErrNotRetired is what RetireFixes' error wraps when a fix could not be taken off the board, where
// bash's retire_fixes failed; an error without it is only a read's.
var ErrNotRetired = errors.New("a fix-main story could not be taken off the board")

// redsSHA is a whole commit sha, the one form a red's ancestry is judged in.
var redsSHA = regexp.MustCompile(`^[0-9a-f]{40}$`)

// Reds reads the red-main log and takes superseded fix-main stories off the board. A key is MainKey's
// `<owner/repo> <base>`, and a short sha names the story fix-main-<short sha>.
type Reds struct {
	// Items reads and deletes the board's stories; its Store, Board and ProjectDir are the project's.
	Items frontmatter.Writer
	// Move takes a story off a board outside the project's repo; nil on a board in it (DeleteItem).
	Move frontmatter.Move
	// Events is events.tsv's path.
	Events string
	Repo   iface.Repo
	Host   iface.CodeHost
	// RefWait bounds each git read of the project's clone: base.RefReadWait.
	RefWait time.Duration
	// Buildable is buildable_story <story file> and Started one_off_started <slug> (internal/next's
	// ReadyDeps).
	Buildable func(file string) (bool, error)
	Started   func(slug string) (bool, error)
	// Fetch is fetch_branch over the project's clone: it fetches origin's base. One that fails leaves
	// the commits the clone has.
	Fetch func(base string)
	// Record is record_event.
	Record func(command, target, outcome string)
}

// redsRow is one events.tsv line, its outcome without the key=value tail.
type redsRow struct{ command, target, outcome string }

// redsRows is events.tsv's lines, none when there is no file.
func (r Reds) redsRows() ([]redsRow, error) {
	data, err := r.redsEvents()
	if err != nil {
		return nil, err
	}
	var rows []redsRow
	for line := range strings.SplitSeq(string(data), "\n") {
		if f := strings.Split(line, "\t"); len(f) >= redsColumns {
			rows = append(rows, redsRow{command: f[1], target: f[2], outcome: eventsoutcome.Outcome(f)})
		}
	}
	return rows, nil
}

// redsEvents is events.tsv's bytes, none when there is no file.
func (r Reds) redsEvents() ([]byte, error) {
	data, err := r.Items.Store.ReadFile(r.Events)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return data, err
}

// redsWords is a line's words, and "" for each of the first three it lacks.
func redsWords(s string) []string {
	return append(strings.Fields(s), "", "", "")
}

// redsKey is the key an outcome starts with.
func redsKey(words []string) string { return words[0] + " " + words[1] }

// redsShort is sha's short form.
func redsShort(sha string) string { return sha[:min(len(sha), redsShortLen)] }

// KeyReds is key_reds: the shas of key's main-red lines, each once, sorted. With live, only those no
// main-green has cleared since their last main-red: one that names the red, or one that names no red
// (an older record), which clears every red logged before it. The error is an events.tsv that is there
// and cannot be read: whether the base is red is then not known.
func (r Reds) KeyReds(key string, live bool) ([]string, error) {
	rows, err := r.redsRows()
	if err != nil {
		return nil, err
	}
	red := map[string]bool{} // each red, and whether it is live
	for _, row := range rows {
		switch {
		case row.command == mainRed && strings.HasPrefix(row.outcome, key+" "):
			red[row.target] = true
		case row.command == redsGreen && strings.HasPrefix(row.outcome+" ", key+" "):
			named := redsWords(row.outcome)[redsNamed-1]
			for sha := range red {
				if named == "" || named == sha {
					red[sha] = false
				}
			}
		}
	}
	var out []string
	for sha, isLive := range red {
		if isLive || !live {
			out = append(out, sha)
		}
	}
	slices.Sort(out)
	return out, nil
}

// redsLine is one red as RedMains prints it, and where in the log it stands.
type redsLine struct {
	sha, text string
	row       int
}

// redsAt names a red of a key by its short sha.
type redsAt struct{ key, short string }

// redsLog is red_mains' walk of the log: each key's last red, every red logged, and those a
// main-green has cleared since.
type redsLog struct {
	last    map[string]redsLine
	logged  map[redsAt]redsLine
	cleared map[redsAt]bool
}

// RedMains is red_mains: `<sha> <owner/repo> <base> <checks>` for each key whose last main-red has no
// main-green after it that clears it (one that names its sha, or names none), oldest first. A last red
// whose fix then retired, superseded by another red's, gives way to that red, whose fix covers the
// base, unless a main-green has cleared that red already.
func (r Reds) RedMains() ([]string, error) {
	rows, err := r.redsRows()
	if err != nil {
		return nil, err
	}
	log := redsLog{last: map[string]redsLine{}, logged: map[redsAt]redsLine{}, cleared: map[redsAt]bool{}}
	for n, row := range rows {
		covers, retired := strings.CutPrefix(row.outcome, redsRetired+redsSuperseded)
		switch {
		case row.command == mainRed:
			log.red(n, row)
		case row.command == redsFixMain && retired:
			log.superseded(n, strings.TrimPrefix(row.target, Prefix), covers)
		case row.command == redsGreen:
			log.green(redsWords(row.outcome))
		}
	}
	lines := make([]redsLine, 0, len(log.last))
	for _, l := range log.last {
		lines = append(lines, l)
	}
	// One retired line can move two keys' reds to the same row: sort -n then orders them by their text.
	slices.SortFunc(lines, func(a, b redsLine) int {
		if a.row != b.row {
			return a.row - b.row
		}
		return strings.Compare(a.text, b.text)
	})
	var out []string
	for _, l := range lines {
		out = append(out, l.text)
	}
	return out, nil
}

// red takes a main-red line.
func (l redsLog) red(n int, row redsRow) {
	at := redsAt{redsKey(redsWords(row.outcome)), redsShort(row.target)}
	l.last[at.key] = redsLine{sha: row.target, text: row.target + " " + row.outcome, row: n}
	l.logged[at] = l.last[at.key]
	delete(l.cleared, at)
}

// superseded takes a retired line: the fix of short is covered by the fix of by.
func (l redsLog) superseded(n int, short, by string) {
	for key, last := range l.last {
		at := redsAt{key, by}
		if covering, ok := l.logged[at]; ok && redsShort(last.sha) == short && !l.cleared[at] {
			covering.row = n
			l.last[key] = covering
		}
	}
}

// green takes a main-green line's words.
func (l redsLog) green(words []string) {
	key, named := redsKey(words), words[redsNamed-1]
	for at := range l.logged {
		if at.key == key && (named == "" || at.short == redsShort(named)) {
			l.cleared[at] = true
		}
	}
	if named == "" || l.last[key].sha == named {
		delete(l.last, key)
	}
}

// redsStory is fix-main-<short>'s story file.
func (r Reds) redsStory(short string) string {
	return r.Items.Board + "/stories/" + Prefix + short + ".md"
}

// redsOnBoard is the shas of key's live reds whose fix-main story is on the board.
func (r Reds) redsOnBoard(key string) ([]string, error) {
	reds, err := r.KeyReds(key, true)
	return slices.DeleteFunc(reds, func(sha string) bool {
		return !redsSHA.MatchString(sha) || !r.Items.Store.IsFile(r.redsStory(redsShort(sha)))
	}), err
}

// MainRed is main_red: RedMains' newest line whose fix-main story is on the board and buildable, so
// not one escalated to the lead, with no build; "" when there is none.
func (r Reds) MainRed() (string, error) {
	lines, err := r.RedMains()
	for _, line := range slices.Backward(lines) {
		short := redsShort(redsWords(line)[0])
		if short == "" || !r.Items.Store.IsFile(r.redsStory(short)) {
			continue
		}
		buildable, berr := r.Buildable(r.redsStory(short))
		err = errors.Join(err, berr)
		if !buildable {
			continue
		}
		started, serr := r.Started(Prefix + short)
		err = errors.Join(err, serr)
		if !started {
			return line, err
		}
	}
	return "", err
}

// FixUnstarted is fix_unstarted: fix-main-<short> is on the board, ready, and no build has begun. A
// started check that fails counts as begun.
func (r Reds) FixUnstarted(short string) (bool, error) {
	// A story that is off the board has no status.
	status, _, err := r.Items.FM(r.redsStory(short), "status")
	if err != nil || strings.TrimRight(string(status), "\n") != redsReady {
		return false, err
	}
	started, err := r.Started(Prefix + short)
	return !started && err == nil, err
}

// FixMovable is fix_movable: fix-main-<short> may move into a newer red's story. It is unstarted
// (FixUnstarted) and nobody holds it: it is buildable, so not escalated to the lead, has no held_for:,
// and is under no lead hold. A held_for: or a hold that cannot be read counts as a hold.
func (r Reds) FixMovable(short string) (bool, error) {
	if unstarted, err := r.FixUnstarted(short); !unstarted {
		return false, err
	}
	if buildable, err := r.Buildable(r.redsStory(short)); !buildable {
		return false, err
	}
	heldFor, _, err := r.Items.GetFM(r.redsStory(short), "held_for")
	if err != nil || strings.TrimRight(string(heldFor), "\n") != "" {
		return false, err
	}
	events, err := r.redsEvents()
	if err != nil {
		return false, err
	}
	_, held := hold.Why(events, Prefix+short)
	return !held, nil
}

// FixOpen is fix_open: the short sha of the red RedMains names for key, when its fix-main story may
// move (FixMovable); "" when there is none.
func (r Reds) FixOpen(key string) (string, error) {
	lines, err := r.RedMains()
	if err != nil {
		return "", err
	}
	i := slices.IndexFunc(lines, func(line string) bool { return redsKey(redsWords(line)[1:]) == key })
	if i < 0 {
		return "", nil
	}
	sha := redsWords(lines[i])[0]
	if !redsSHA.MatchString(sha) {
		return "", nil
	}
	if movable, err := r.FixMovable(redsShort(sha)); !movable {
		return "", err
	}
	return redsShort(sha), nil
}

// redsGit is one read of the project's clone, stdin on its stdin; ok is false unless git exits 0 in
// time.
func (r Reds) redsGit(stdin string, args ...string) (out string, ok bool) {
	got, err := r.Repo.Run(iface.GitCall{Dir: r.Items.ProjectDir, Bound: r.RefWait, Args: args, Stdin: stdin})
	return got.Stdout, err == nil && !got.TimedOut && got.Code == 0
}

// FixAncestry is fix_ancestry: whether RetireFixes can judge key's fixes by ancestry, read before
// fix_main takes its lock. It can when key's repo is the project's clone's origin, as another repo's
// commits are not there. It then fetches the base unless the clone has sha and every live red of key
// whose story is on the board; a red the clone still lacks is left unjudged. An events.tsv that cannot
// be read names no other red.
func (r Reds) FixAncestry(key, sha string) bool {
	repo, branch, _ := strings.Cut(key, " ")
	if own := r.redsOrigin(); own == "" || own != repo {
		return false
	}
	others, _ := r.redsOnBoard(key)
	for _, s := range append([]string{sha}, others...) {
		if _, ok := r.redsGit("", "cat-file", "-e", s+"^{commit}"); !ok {
			r.Fetch(branch)
			break
		}
	}
	return true
}

// redsOrigin is the owner/name gh gives the clone's origin, lower-cased; "" when git or gh does not say.
func (r Reds) redsOrigin() string {
	origin, ok := r.redsGit("", "remote", "get-url", "origin")
	if !ok {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), redsAncestryWait)
	defer cancel()
	got := r.Host.Run(ctx, "repo", "view", strings.TrimRight(origin, "\n"), "--json", "nameWithOwner")
	if got.NoStart != nil || got.CutShort || got.Signal != 0 || got.Exit != 0 {
		return ""
	}
	var repo struct {
		Name string `json:"nameWithOwner"`
	}
	if json.Unmarshal(got.Stdout, &repo) != nil {
		return ""
	}
	return strings.ToLower(repo.Name)
}

// Superseded is a fix-main story a newer red's fix covers, each named by its red's short sha.
type Superseded struct{ Short, By string }

// FixSuperseded is fix_superseded: each unstarted fix (FixUnstarted) of key whose red another red of
// key descends from, in whichever order the two were logged. Only a live red whose fix-main story is
// on the board, started or not, counts, and By is one no such red descends from. Ancestry is read in
// the project's clone, with no network. A red the clone lacks retires nothing and covers nothing, nor
// does a pair whose ancestry read fails: one fix too many beats a lost one.
func (r Reds) FixSuperseded(key string) ([]Superseded, error) {
	reds, err := r.redsOnBoard(key)
	if len(reds) < 2 { // no other red to cover one
		return nil, err
	}
	var unstarted []string
	for _, sha := range reds {
		yes, uerr := r.FixUnstarted(redsShort(sha))
		err = errors.Join(err, uerr)
		if yes {
			unstarted = append(unstarted, sha)
		}
	}
	if len(unstarted) == 0 {
		return nil, err
	}
	have, tips := r.redsTips(reds)
	refs := base.Refs{Repo: r.Repo, Dir: r.Items.ProjectDir}
	var out []Superseded
	for _, sha := range unstarted {
		if !slices.Contains(have, sha) || slices.Contains(tips, sha) {
			continue
		}
		i := slices.IndexFunc(tips, func(tip string) bool { return refs.RefIn(sha, tip, r.RefWait) == base.RefInYes })
		if i >= 0 {
			out = append(out, Superseded{Short: redsShort(sha), By: redsShort(tips[i])})
		}
	}
	return out, err
}

// redsTips is the reds the clone has as commits, and those of them no other descends from. Both are
// empty when git does not say.
func (r Reds) redsTips(reds []string) (have, tips []string) {
	objects, ok := r.redsGit(strings.Join(reds, "\n")+"\n", "cat-file", "--batch-check="+redsBatch)
	if !ok {
		return nil, nil
	}
	for line := range strings.Lines(objects) {
		if w := redsWords(line); w[1] == redsCommit {
			have = append(have, w[0])
		}
	}
	if len(have) == 0 {
		return nil, nil
	}
	out, ok := r.redsGit("", append([]string{"merge-base", "--independent"}, have...)...)
	if !ok {
		return nil, nil
	}
	return have, strings.Fields(out)
}

// RetireFixes is retire_fixes: it takes off the board each fix-main story of key that no build has
// started (FixUnstarted) and that a newer red's fix covers (FixSuperseded), logs its retired: event
// and gives a `retired: <story> (<why>)` line for each. fix_main calls it so only when FixAncestry says
// yes. With a why (a green main; bash's `- <why>`) it retires every unstarted one, for that why, in any
// repo. A fix building or in review is left to its builder. A delete that fails stops it, that fix not
// logged, and the error wraps ErrNotRetired.
func (r Reds) RetireFixes(key, why string) ([]string, error) {
	fixes, err := r.redsToRetire(key, why)
	var lines []string
	for _, f := range fixes {
		unstarted, uerr := r.FixUnstarted(f.Short)
		err = errors.Join(err, uerr)
		if !unstarted {
			continue
		}
		said := why
		if said == "" {
			said = redsSuperseded + f.By
		}
		if _, derr := r.Items.DeleteItem(r.redsStory(f.Short), r.Move); derr != nil {
			return lines, errors.Join(err, ErrNotRetired, derr)
		}
		r.Record(redsFixMain, Prefix+f.Short, redsRetired+said)
		lines = append(lines, redsRetired+Prefix+f.Short+" ("+said+")")
	}
	return lines, err
}

// redsToRetire is the fixes RetireFixes looks at: the superseded ones, or with a why each red's of key.
func (r Reds) redsToRetire(key, why string) ([]Superseded, error) {
	if why == "" {
		return r.FixSuperseded(key)
	}
	reds, err := r.KeyReds(key, false)
	var out []Superseded
	for _, sha := range reds {
		out = append(out, Superseded{Short: redsShort(sha)})
	}
	return slices.Compact(out), err
}
