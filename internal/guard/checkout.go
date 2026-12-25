package guard

// checkout.go is the guard's reads of a checkout (hooks/merge-guard.sh's git, git_dirs, main_checkout,
// swarm_dir, project, status, overwrites, drops_changes and displaced): git through iface.Repo and the
// tree through iface.Store, each as the Python reads it.

import (
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// gitBound is how long one git the guard runs may take. The Python bounds none, and hooks.json gives
// the guard no timeout, so a hung git would stall every Bash call.
const gitBound = 10 * time.Second

// ErrGitBound is a git that gitBound cut short. It is no failed git: every caller passes it up, so the
// guard answers that it cannot judge the call.
var ErrGitBound = fmt.Errorf("git ran past the guard's bound of %s", gitBound)

// checkoutUnmerged are git status's codes of a conflict, which --ours/--theirs resolves (UNMERGED).
var checkoutUnmerged = map[string]bool{"DD": true, "AU": true, "UD": true, "UA": true, "DU": true, "AA": true, "UU": true}

// checkoutError is an error the Python raises past the function, named by its class.
type checkoutError struct{ class, text string }

func (e *checkoutError) Error() string { return e.class + ": " + e.text }

// PyClass is the Python exception's class, which the hook's refusal names.
func (e *checkoutError) PyClass() string { return e.class }

// checkoutGit is git(d, *args): git -C d with LC_ALL=C, its stdout read as text=True reads it (UTF-8,
// \r\n and \r as \n), and "" where the Python gives None, for a git that fails or cannot start (every
// caller reads None and "" alike). Output on either stream that is not UTF-8 is UnicodeDecodeError,
// even from a git that failed; a NUL in d or an argument is ValueError and starts nothing.
func checkoutGit(r iface.Repo, d string, args ...string) (string, error) {
	if strings.Contains(d, "\x00") || slices.ContainsFunc(args, func(a string) bool { return strings.Contains(a, "\x00") }) {
		return "", &checkoutError{"ValueError", "embedded null byte"}
	}
	got, err := r.Run(iface.GitCall{Dir: d, Env: []string{"LC_ALL=C"}, Bound: gitBound, Args: args})
	if err != nil {
		return "", nil // OSError: git could not start
	}
	if got.TimedOut {
		return "", ErrGitBound
	}
	if !utf8.ValidString(got.Stdout) || !utf8.ValidString(got.Stderr) {
		return "", &checkoutError{"UnicodeDecodeError", "'utf-8' codec can't decode git's output"}
	}
	if got.Code != 0 {
		return "", nil
	}
	return strings.ReplaceAll(strings.ReplaceAll(got.Stdout, "\r\n", "\n"), "\r", "\n"), nil
}

// checkoutGitDirs is git_dirs(d): the checkout d is in and its repository's main checkout, both made
// physical, or "" for each outside a git repository. Output of one line is ValueError, as the unpack
// raises.
func checkoutGitDirs(r iface.Repo, s iface.Store, d string) (top, main string, err error) {
	out, err := checkoutGit(r, d, "rev-parse", "--path-format=absolute", "--show-toplevel", "--git-common-dir")
	if err != nil || out == "" {
		return "", "", err
	}
	lines := strings.SplitN(out, "\n", 3)
	if len(lines) < 2 {
		return "", "", &checkoutError{"ValueError", "not enough values to unpack (expected 2, got 1)"}
	}
	return checkoutReal(s, lines[0]), checkoutReal(s, checkoutDirname(lines[1])), nil
}

// checkoutMainCheckout is main_checkout(d): d as it sits in its repo's main checkout, the main checkout
// and then d past as many characters as the checkout's path has; "" outside git.
func checkoutMainCheckout(r iface.Repo, s iface.Store, d string) (string, error) {
	top, main, err := checkoutGitDirs(r, s, d)
	if err != nil || top == "" {
		return "", err
	}
	rest := []rune(d)
	return main + string(rest[min(utf8.RuneCountInString(top), len(rest)):]), nil
}

// checkoutSwarmDir is swarm_dir(d): the nearest folder at or above d with a .claude/swarm/, or "".
func checkoutSwarmDir(s iface.Store, d string) string {
	for d != "" && !checkoutIsDir(s, checkoutJoin(d, ".claude/swarm")) {
		if up := checkoutDirname(d); up != d {
			d = up
		} else {
			d = ""
		}
	}
	return d
}

// checkoutProject is project(cwd): the swarm project cwd is in, looked for from cwd made physical, then
// from its main checkout, since a story worktree has no untracked .claude/swarm/; "" for none.
func checkoutProject(r iface.Repo, s iface.Store, cwd string) (string, error) {
	d := checkoutReal(s, cwd)
	if p := checkoutSwarmDir(s, d); p != "" {
		return p, nil
	}
	main, err := checkoutMainCheckout(r, s, d)
	if err != nil {
		return "", err
	}
	return checkoutSwarmDir(s, main), nil
}

// checkoutStatus is status(d, paths): git status --porcelain's lines for tracked files with a change,
// under paths when given, split as str.splitlines splits.
func checkoutStatus(r iface.Repo, d string, paths []string) ([]string, error) {
	// --no-optional-locks: a status that refreshes the index would take index.lock from another git.
	args := append([]string{"--no-optional-locks", "status", "--porcelain", "--untracked-files=no", "--"}, paths...)
	out, err := checkoutGit(r, d, args...)
	return checkoutLines(out), err
}

// checkoutOverwrites is overwrites(d, paths, staged): the files under paths whose change a checkout or
// restore overwrites, an unstaged one, or a staged one too when staged. A conflicted path is not
// counted. A line too short for its worktree code, when it is read, is IndexError.
func checkoutOverwrites(r iface.Repo, d string, paths []string, staged bool) ([]string, error) {
	lines, err := checkoutStatus(r, d, paths)
	if err != nil {
		return nil, err
	}
	var files []string
	for _, line := range lines {
		rs := []rune(line)
		if checkoutUnmerged[string(rs[:min(2, len(rs))])] {
			continue
		}
		if !staged && len(rs) < 2 {
			return nil, &checkoutError{"IndexError", "string index out of range"}
		}
		if staged || rs[1] != ' ' {
			files = append(files, string(rs[min(3, len(rs)):]))
		}
	}
	return files, nil
}

// checkoutDropsChanges is drops_changes(d, rest): whether git checkout <rest>, run in d, overwrites a
// change, a staged one too when it checks out from a commit (HEAD -- f, main f). With no --, the first
// word is read as a commit when it names a tree.
func checkoutDropsChanges(r iface.Repo, d string, rest []string) (bool, error) {
	var src, paths []string
	if k := slices.Index(rest, "--"); k >= 0 {
		src, paths = checkoutNoOptions(rest[:k]), rest[k+1:]
	} else {
		paths = checkoutNoOptions(rest)
		src = paths[:min(1, len(paths))]
	}
	if len(paths) == 0 {
		return false, nil
	}
	commit := false
	for _, w := range src {
		out, err := checkoutGit(r, d, "rev-parse", "--verify", "--quiet", w+"^{tree}")
		if err != nil {
			return false, err
		}
		if out != "" {
			commit = true
			break
		}
	}
	files, err := checkoutOverwrites(r, d, paths, commit)
	return len(files) > 0, err
}

// checkoutDisplaced is displaced(top, target, keep): the files in top the index lacks, untracked or
// ignored, that writing commit target's files deletes or overwrites, of those in keep unless keep is
// nil (the Python's None). That is a folder at a file's path (not a symlink to one), a file at one of
// its folders, or a file at its path with other content, by one git hash-object per path, where a
// failed hash counts as other content. A tree entry with no mode before its tab is IndexError.
func checkoutDisplaced(r iface.Repo, s iface.Store, top, target string, keep map[string]bool) ([]string, error) {
	listed, err := checkoutGit(r, top, "ls-files", "-z")
	if err != nil {
		return nil, err
	}
	index := map[string]bool{}
	for p := range strings.SplitSeq(listed, "\x00") {
		index[p] = true
	}
	tree, err := checkoutGit(r, top, "ls-tree", "-r", "-z", target)
	if err != nil {
		return nil, err
	}
	var order []string
	blobs := map[string]string{} // the blob the commit has at each path the index lacks
	for e := range strings.SplitSeq(tree, "\x00") {
		meta, p, _ := strings.Cut(e, "\t")
		if p == "" || index[p] || (keep != nil && !keep[p]) {
			continue
		}
		fields := strings.FieldsFunc(meta, checkoutSpace)
		if len(fields) == 0 {
			return nil, &checkoutError{"IndexError", "list index out of range"}
		}
		if _, ok := blobs[p]; !ok {
			order = append(order, p)
		}
		blobs[p] = fields[len(fields)-1]
	}
	lost, same := checkoutInTheWay(s, top, order, index)
	// One path per hash-object: a path it cannot read fails the call, and must not hide the others.
	for _, p := range same {
		out, err := checkoutGit(r, top, "hash-object", "--", p)
		if err != nil {
			return nil, err
		}
		if strings.TrimFunc(out, checkoutSpace) != blobs[p] {
			lost = append(lost, p)
		}
	}
	return lost, nil
}

// checkoutInTheWay splits displaced's paths, in order, into those lost (a folder at the path, or a file
// at one of its folders the index lacks) and those with something at the path to hash.
func checkoutInTheWay(s iface.Store, top string, paths []string, index map[string]bool) (lost, same []string) {
	for _, p := range paths {
		here := checkoutJoin(top, p)
		if checkoutIsDir(s, here) && !checkoutIsLink(s, here) {
			lost = append(lost, p)
			continue
		}
		if checkoutLexists(s, here) {
			same = append(same, p)
			continue
		}
		for i := range len(p) {
			if f := p[:i]; p[i] == '/' && !index[f] && checkoutLexists(s, checkoutJoin(top, f)) && !checkoutIsDir(s, checkoutJoin(top, f)) {
				lost = append(lost, f)
			}
		}
	}
	return lost, same
}

// checkoutNoOptions is words less each that starts with -.
func checkoutNoOptions(words []string) []string {
	var kept []string
	for _, w := range words {
		if !strings.HasPrefix(w, "-") {
			kept = append(kept, w)
		}
	}
	return kept
}

// checkoutReal is os.path.realpath(p) for an absolute p, as every caller's is, one part at a time: each
// folder on the way made physical through Store.RealPath before the next part, so a .. after a
// symlink goes up from where the link leads. A part that is missing, or no folder, is kept as written,
// so a missing cwd still walks up. Store reads no link's target, so a symlink to a file, and a dangling
// one, stay as written where the Python follows them.
func checkoutReal(s iface.Store, p string) string {
	at := "/"
	for _, part := range strings.Split(p, "/") {
		switch part {
		case "", ".":
			continue
		case "..":
			at = path.Dir(at)
			continue
		}
		at = checkoutJoin(at, part)
		if real, err := s.RealPath(at); err == nil {
			at = real
		}
	}
	return at
}

// checkoutDirname is os.path.dirname(p): p up to its last /, with the slashes that end it dropped
// unless it is slashes alone.
func checkoutDirname(p string) string {
	head := p[:strings.LastIndex(p, "/")+1]
	if trimmed := strings.TrimRight(head, "/"); trimmed != "" {
		return trimmed
	}
	return head
}

// checkoutJoin is os.path.join(a, b): b when it is absolute, else a and b with one / between, and no
// cleaning, so the os reads the path as the Python's did.
func checkoutJoin(a, b string) string {
	if strings.HasPrefix(b, "/") {
		return b
	}
	if a == "" || strings.HasSuffix(a, "/") {
		return a + b
	}
	return a + "/" + b
}

// checkoutIsDir is os.path.isdir: a folder, its symlinks followed.
func checkoutIsDir(s iface.Store, p string) bool {
	info, err := s.Stat(p)
	return err == nil && info.IsDir()
}

// checkoutIsLink is os.path.islink.
func checkoutIsLink(s iface.Store, p string) bool {
	info, err := s.Lstat(p)
	return err == nil && info.Mode()&fs.ModeSymlink != 0
}

// checkoutLexists is os.path.lexists: anything at p, a dangling symlink too.
func checkoutLexists(s iface.Store, p string) bool {
	_, err := s.Lstat(p)
	return err == nil
}

// checkoutSpace is whitespace as Python's str.split() and str.strip() have it, which counts U+001C to
// U+001F where Go's unicode.IsSpace does not.
func checkoutSpace(r rune) bool {
	switch r {
	case '\t', '\n', '\v', '\f', '\r', 0x1c, 0x1d, 0x1e, 0x1f, ' ', 0x85, 0xa0, 0x1680, 0x2028, 0x2029, 0x202f, 0x205f, 0x3000:
		return true
	}
	return r >= 0x2000 && r <= 0x200a
}

// checkoutLines is str.splitlines(text): split at \n, \v, \f, \r, U+001C to U+001E, U+0085, U+2028
// and U+2029, \r\n as one, with no line after a final break.
func checkoutLines(text string) []string {
	var lines []string
	for text != "" {
		i := strings.IndexFunc(text, func(r rune) bool {
			return strings.ContainsRune("\n\v\f\r\x1c\x1d\x1e\u0085\u2028\u2029", r)
		})
		if i < 0 {
			return append(lines, text)
		}
		lines = append(lines, text[:i])
		r, size := utf8.DecodeRuneInString(text[i:])
		text = text[i+size:]
		if r == '\r' {
			text = strings.TrimPrefix(text, "\n")
		}
	}
	return lines
}
