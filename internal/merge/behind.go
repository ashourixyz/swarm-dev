package merge

// The Python ci_gate's behind and merged modes, `behind <owner/repo> <sha> <base> <board paths> <wait>` and
// `merged <owner/repo> <head> <new> <second>`, with Unlisted (the Python ci_gate's lines 16-18 and 180-237,
// and their arms), over hostCalls' gh. The binary's _ci-gate entry runs them.
//
// Where the Python ci_gate wraps a KeyError or a TypeError in its unreadable-compare Err, its text ends with
// Python's repr of that exception. A KeyError's repr is written word for word. A TypeError's text
// changes between Python versions, so the Go writes the same prefix and its own reason.

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

func init() {
	registerMode("behind", behindMode)
	registerMode("merged", mergedMode)
}

// behindWords is how many arguments behind reads as they are after <owner/repo>: <sha>, <base> and
// <board paths>. <wait> follows, as Python's float() reads it.
const behindWords = 3

// mergedWords is how many arguments merged reads after <owner/repo>: <head>, <new> and <second>.
const mergedWords = 3

// mergedShown is how many paths merged's line names before it says how many more there are.
const mergedShown = 5

// mergedListed is merged's exit when it lists a path.
const mergedListed = 1

// behindReadme is the file name behind counts as off the board wherever it is, since a test may check
// it.
const behindReadme = "README.md"

// behindQuoteSafe is what Python's urllib.parse.quote leaves as it is beside ASCII letters and digits.
const behindQuoteSafe = "_.-~"

// Unlisted is the Python ci_gate's Unlisted: behind's compare lists no file for its commits, or may have cut
// its list short. Merging the base in clears it. behind's arm prints it and exits unlistedExit.
type Unlisted struct{ msg string }

func (e *Unlisted) Error() string { return e.msg }

// behindCall is one behind: the compare of sha with base on repo, the board's paths, the seconds
// between reads, and the sleep that waits them.
type behindCall struct {
	repo, sha, base string
	board           []string
	wait            float64
	sleep           func(time.Duration)
}

// behindMode is the Python ci_gate's behind arm: the commit count, then each off-board path, one a line; an
// Unlisted printed as an error with exit unlistedExit. Python reads every argument before behind
// runs, so a missing one, or a <wait> float() refuses, fails before any gh call.
func behindMode(d Deps, repo string, args []string) (int, error) {
	if len(args) <= behindWords {
		return 0, errors.New(indexOut)
	}
	wait, err := pyFloatStr(args[behindWords])
	if err != nil {
		return 0, err
	}
	c := behindCall{repo: repo, sha: args[0], base: args[1], wait: wait, sleep: d.Sleep}
	for _, b := range strings.Split(args[2], "\n") {
		if b != "" {
			c.board = append(c.board, b)
		}
	}
	n, off, err := hostCalls{d.Host}.behind(context.Background(), c)
	var unlisted *Unlisted
	switch {
	case errors.As(err, &unlisted):
		// The exit code already says the compare cannot be listed; a stream that cannot take the line
		// cannot change it.
		_, _ = fmt.Fprintln(d.Stdout, "error "+unlisted.Error())
		return unlistedExit, nil
	case err != nil:
		return 0, err
	}
	_, _ = fmt.Fprintln(d.Stdout, strings.Join(append([]string{Str(n)}, off...), "\n"))
	return 0, nil
}

// behind is the Python ci_gate's behind: the commits base has that sha lacks, and each path they change that
// is off the board (a renamed file's old path too), from compare sha...base. Its ahead_by counts them,
// as an Int or a bool, which Python's isinstance takes as an int. A path is on the board as onBoard
// has it, but a README.md there is off it. A gh Err that transient matches in gh's own words is read
// again, readTries reads in all, c.wait seconds apart; any other error fails at once. A list of
// compareFiles or more may be cut short, and commits with no file listed may be a list GitHub left
// out: both are an Unlisted.
func (h hostCalls) behind(ctx context.Context, c behindCall) (any, []string, error) {
	base, err := behindQuote(c.base)
	if err != nil {
		return nil, nil, err
	}
	path := "repos/" + c.repo + "/compare/" + c.sha + "..." + base
	out, err := h.behindRead(ctx, path, c)
	if err != nil {
		return nil, nil, err
	}
	answer, err := Loads(out)
	if err != nil {
		return nil, nil, fmt.Errorf("%s: %w", path, err)
	}
	sha := cutRunes(c.sha, shortSHA)
	unreadable := func(why string) error { return errf("unreadable compare of %s with %s: %s", sha, c.base, why) }
	d, ok := answer.(*Object)
	if !ok {
		return nil, nil, unreadable("the answer is not an object")
	}
	n, files, err := behindGet(d, "ahead_by", "files")
	if err != nil {
		return nil, nil, unreadable(err.Error())
	}
	list, ok := behindItems(files)
	if !ok {
		return nil, nil, unreadable("files is not a list")
	}
	var paths []any
	for _, v := range list {
		f, name, err := behindFile(v)
		if err != nil {
			return nil, nil, unreadable(err.Error())
		}
		for _, p := range []any{name, pyGet(f, "previous_filename")} {
			if pyTruthy(p) {
				paths = append(paths, p)
			}
		}
	}
	switch n.(type) {
	case Int, bool:
	default:
		return nil, nil, unreadable("ahead_by " + Repr(n))
	}
	if len(list) >= compareFiles {
		return nil, nil, &Unlisted{fmt.Sprintf("the compare of %s with %s lists %d files, so it may be cut short", sha, c.base, len(list))}
	}
	if pyTruthy(n) && len(paths) == 0 {
		count, _ := pyD(n) // an Int or a bool, which pyD always prints
		return nil, nil, &Unlisted{fmt.Sprintf("the compare of %s with %s lists no file for %s commit(s)", sha, c.base, count)}
	}
	off, err := behindOff(paths, c.board)
	return n, off, err
}

// behindRead is behind's read loop: gh api path, read again after a transient Err, as the doc of
// behind says. A c.wait time.sleep refuses fails at the first sleep, as Python's does.
func (h hostCalls) behindRead(ctx context.Context, path string, c behindCall) (string, error) {
	for i := 0; ; i++ {
		out, err := h.gh(ctx, "api", path)
		var failed *Err
		if err == nil || i == readTries-1 || !errors.As(err, &failed) || !transient.MatchString(ghWords(err)) {
			return out, err
		}
		pause, err := sleepLength(c.wait)
		if err != nil {
			return "", err
		}
		c.sleep(pause)
	}
}

// behindOff is the paths that are off the board, in order. A path that is not a string has no
// rsplit, so it fails as Python's AttributeError does, word for word.
func behindOff(paths []any, board []string) ([]string, error) {
	var off []string
	for _, v := range paths {
		p, ok := v.(string)
		if !ok {
			return nil, fmt.Errorf("'%s' object has no attribute 'rsplit'", pyTypeName(v))
		}
		if p[strings.LastIndexByte(p, '/')+1:] == behindReadme || !onBoard(p, board) {
			off = append(off, p)
		}
	}
	return off, nil
}

// behindQuote is Python's urllib.parse.quote(s, safe=""): each byte of s's UTF-8 but an ASCII letter
// or digit and behindQuoteSafe as %XX. Python's argv holds a byte that is not UTF-8 as a surrogate,
// which quote's UTF-8 refuses, so such an s is an error that is not an Err, as Python's
// UnicodeEncodeError is not one.
func behindQuote(s string) (string, error) {
	if !utf8.ValidString(s) {
		return "", fmt.Errorf("the base %s is not UTF-8, so it cannot be quoted", Repr(s))
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if c := s[i]; isAlnum(c) || strings.IndexByte(behindQuoteSafe, c) >= 0 {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String(), nil
}

// behindGet is Python's o[a], o[b]: both values, or the KeyError's repr for the first key o lacks.
func behindGet(o *Object, a, b string) (any, any, error) {
	va, ok := o.Get(a)
	if !ok {
		return nil, nil, behindKeyError(a)
	}
	vb, ok := o.Get(b)
	if !ok {
		return nil, nil, behindKeyError(b)
	}
	return va, vb, nil
}

// behindKeyError is Python's repr of KeyError(key).
func behindKeyError(key string) error { return errors.New("KeyError(" + Repr(key) + ")") }

// behindItems is what Python's for loop over a compare's files visits: a list's items. An empty
// object or an empty string has none. Any other value cannot be iterated, or gives a first item, a key
// or a character, that Python's ["filename"] refuses: false, as for Python's TypeError.
func behindItems(v any) ([]any, bool) {
	switch v := v.(type) {
	case []any:
		return v, true
	case *Object:
		return nil, len(v.keys) == 0
	case string:
		return nil, v == ""
	}
	return nil, false
}

// behindFile is Python's f["filename"] on v, a compare's file: v as an object and its filename. One
// that is not an object is a TypeError, given its own reason, and one with no filename the KeyError's
// repr.
func behindFile(v any) (*Object, any, error) {
	f, ok := v.(*Object)
	if !ok {
		return nil, nil, errors.New("a file is not an object")
	}
	name, ok := f.Get("filename")
	if !ok {
		return nil, nil, behindKeyError("filename")
	}
	return f, name, nil
}

// mergedCall is one merged: whether new, a merge of second into head on repo, takes its files whole
// from second.
type mergedCall struct{ repo, head, new, second string }

// mergedMode is the Python ci_gate's merged arm: nothing and exit 0 when merged lists no path, else the first
// mergedShown paths, ", " between them, then " and <n> more" when there are more, and mergedListed.
func mergedMode(d Deps, repo string, args []string) (int, error) {
	if len(args) < mergedWords {
		return 0, errors.New(indexOut)
	}
	extra, err := hostCalls{d.Host}.merged(context.Background(), mergedCall{repo: repo, head: args[0], new: args[1], second: args[2]})
	if err != nil {
		return 0, err
	}
	if len(extra) == 0 {
		return 0, nil
	}
	line := strings.Join(extra[:min(mergedShown, len(extra))], ", ")
	if len(extra) > mergedShown {
		line += fmt.Sprintf(" and %d more", len(extra)-mergedShown)
	}
	_, _ = fmt.Fprintln(d.Stdout, line)
	return mergedListed, nil
}

// merged is the Python ci_gate's merged: the paths new cannot be shown to take whole from second, sorted.
// compare head...new, the merge against head, must list the files compare head...second lists, each
// with the same status, old path and blob, and none of them may be a path compare second...head lists
// (the PR's own changes), a renamed file's old path too. A compare that lists compareFiles files or
// more may be cut short, an Err. A read that fails is an error too, as gh or the answer gives it.
//
// Python keys a compare's files by any filename it can hash. A filename that is not a string is an
// unreadable compare here: GitHub gives none, and Python fails on most when it sorts or prints them.
func (h hostCalls) merged(ctx context.Context, c mergedCall) ([]string, error) {
	var reads [3]map[string]*Object
	for i, pair := range [][2]string{{c.head, c.new}, {c.head, c.second}, {c.second, c.head}} {
		fs, err := h.mergedFiles(ctx, c.repo, pair)
		if err != nil {
			return nil, err
		}
		reads[i] = fs
	}
	got, want, pr := reads[0], reads[1], reads[2]
	ours := map[string]bool{}
	for _, f := range pr {
		keys, err := mergedPaths(f)
		if err != nil {
			return nil, err
		}
		for _, k := range keys {
			ours[k] = true
		}
	}
	names := map[string]bool{}
	for _, fs := range []map[string]*Object{got, want} {
		for n := range fs {
			names[n] = true
		}
	}
	var extra []string
	for _, n := range slices.Sorted(maps.Keys(names)) {
		g, inGot := got[n]
		w, inWant := want[n]
		if !inGot || !inWant || !mergedSame(g, w) {
			extra = append(extra, n)
			continue
		}
		keys, err := mergedPaths(g)
		if err != nil {
			return nil, err
		}
		if slices.ContainsFunc(keys, func(k string) bool { return ours[k] }) {
			extra = append(extra, n)
		}
	}
	return extra, nil
}

// mergedFiles is merged's files(base, tip), with pair its base and its tip: compare base...tip's
// files by filename, the last file given for a name winning, as a Python dict keeps it.
func (h hostCalls) mergedFiles(ctx context.Context, repo string, pair [2]string) (map[string]*Object, error) {
	base, tip := pair[0], pair[1]
	path := "repos/" + repo + "/compare/" + base + "..." + tip
	out, err := h.gh(ctx, "api", path)
	if err != nil {
		return nil, err
	}
	answer, err := Loads(out)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	from, to := cutRunes(base, shortSHA), cutRunes(tip, shortSHA)
	unreadable := func(why string) error { return errf("unreadable compare of %s with %s: %s", from, to, why) }
	d, ok := answer.(*Object)
	if !ok {
		return nil, unreadable("the answer is not an object")
	}
	files, ok := d.Get("files")
	if !ok {
		return nil, unreadable(behindKeyError("files").Error())
	}
	list, ok := behindItems(files)
	if !ok {
		return nil, unreadable("files is not a list")
	}
	fs := map[string]*Object{}
	for _, v := range list {
		f, name, err := behindFile(v)
		if err != nil {
			return nil, unreadable(err.Error())
		}
		s, ok := name.(string)
		if !ok {
			return nil, unreadable("a filename is not a string")
		}
		fs[s] = f
	}
	if len(fs) >= compareFiles {
		return nil, errf("the compare of %s with %s lists %d files, so it may be cut short", from, to, len(fs))
	}
	return fs, nil
}

// mergedSame is merged's change(a) == change(b): the same status, previous_filename and sha, each as
// Python's == has it, a missing one as None.
func mergedSame(a, b *Object) bool {
	for _, k := range []string{"status", "previous_filename", "sha"} {
		if !pyEqual(pyGet(a, k), pyGet(b, k)) {
			return false
		}
	}
	return true
}

// mergedPaths is merged's paths(f), {filename, previous_filename} - {None}, as pyKey keys. A
// previous_filename that is a list or an object cannot go in a Python set, an error that is not an
// Err, as Python's TypeError is not one. Its text names no value, so it is the same whichever file
// merged meets first.
func mergedPaths(f *Object) ([]string, error) {
	keys, err := pyKeys(pyGet(f, "filename"), pyGet(f, "previous_filename"))
	if err != nil {
		return nil, fmt.Errorf("a file's previous_filename is %w", err)
	}
	if keys[1] == noneKey {
		return keys[:1], nil
	}
	return keys, nil
}
