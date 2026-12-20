package epicguard

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/merge"
	"github.com/redscaresu/swarm-dev/internal/pyjson"
)

// This file holds the epic guard's two readers of a PR's files. BoardPRReader is what
// bash's board_read was, the reader of board-pr open (internal/boardpr). MergeReader is merge_read (bin/lib/merge.sh),
// merge's reader, with the file list it reads through: merge_files, merge_gone and merge_from. Each
// has the four methods the guard's rules read a PR through. Base and Head give a file's bytes at the
// PR's base and at its head, From the old path a rename moved a file from, and Ref the base's name.
// The bash readers took their state from their caller's locals (wt, changes, base, head, repo, n and
// only); here each is a field. The binary's epic guard forms read through them
// (cmd/swarm/reader_epicguard.go).

// ErrReaderAbsent is what Base and Head give for a file that is not there at that end: the bash
// reader's exit 1. Any other error is a read that failed, its exit 2, so a caller that checks only
// errors.Is(err, ErrReaderAbsent) never reads a failed read as a missing file. It wraps
// errStageAbsent, which is ErrAbsent, so StageGate and the ticket rules both read it as absent.
var ErrReaderAbsent = fmt.Errorf("%w", errStageAbsent)

const (
	// readerGitBound is the longest one git call of BoardPRReader may run. The bash's ran within
	// board-pr's bound for a local call, 600 s.
	readerGitBound = 30 * time.Second
	// readerOrigin starts the base's name in the project's clone.
	readerOrigin = "origin/"
	// readerRenamed starts a rename's status in git diff --name-status.
	readerRenamed = "R"
	// readerFileReads is GONE_READS: how many times MergeReader reads the PR's files when gh fails
	// with a transient error.
	readerFileReads = 3
	// readerQuoteSafe holds the bytes Python's urllib.parse.quote(s, safe="") leaves as they are.
	readerQuoteSafe = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789_.-~"
	// readerNoPrompt stops git from asking for a credential, as merge_read's fetch does.
	readerNoPrompt = "GIT_TERMINAL_PROMPT=0"
	// readerFetchFailed is merge_read ref's reason when git failed and printed nothing.
	readerFetchFailed = "git fetch failed"
)

var (
	// readerSlashWords is each run of non-blanks that holds a /, a URL or a repo path, which
	// merge_files takes out of gh's error before it looks for a transient word (its sed).
	readerSlashWords = regexp.MustCompile(`[^[:space:]]*/[^[:space:]]*`)
	// readerTransient is WAIT_PR_TRANSIENT as merge_files matches it, grep -iwE: in any case of letters,
	// on any line, as whole words, where a letter, a digit or _ is part of a word.
	readerTransient = regexp.MustCompile(`(?im)(?:^|[^\p{L}\p{N}_])(?:rate limit|timeout|timed out|connection reset|connection refused|EOF|TLS handshake|no such host|network is unreachable|stream error|HTTP (?:408|429|50[0234]))(?:[^\p{L}\p{N}_]|$)`)
)

// BoardPRReader is bash's board_read: board-pr open's reader of the board PR in its worktree, the base at
// origin/<base> and the head in the worktree's files. Repo runs git in the worktree, and Store reads
// its files.
type BoardPRReader struct {
	Repo       iface.Repo
	Store      iface.Store
	Worktree   string // wt: the board PR's worktree
	BaseBranch string // base: the branch the PR goes to, which open has fetched to origin/<base>
	Changes    string // changes: board_changes' lines, git diff -M --name-status from the merge base
}

// Base is `board_read base <path>`: path's bytes at origin/<base>. It is absent when git ls-tree
// lists nothing there, and a failure when ls-tree or git show fails.
func (r BoardPRReader) Base(path string) ([]byte, error) {
	ref := readerOrigin + r.BaseBranch
	listed, err := r.git("ls-tree", "--name-only", ref, "--", path)
	if err != nil {
		return nil, err
	}
	if strings.TrimRight(listed, "\n") == "" {
		return nil, ErrReaderAbsent
	}
	body, err := r.git("show", ref+":"+path)
	if err != nil {
		return nil, err
	}
	return []byte(body), nil
}

// Head is `board_read head <path>`: the bytes of <wt>/<path>. It is absent when that path does not
// stat and is no symlink ([[ -e || -L ]]), and lstat says it does not exist. A path that stats but
// cannot be read, such as a folder or a symlink to nothing, is a failure, as cat failing is. So is a
// lookup that fails for any other reason, such as a folder above it the reader may not enter, where
// bash's [[ -e ]] reads it as absent: an epic that cannot be read must never pass as deleted.
func (r BoardPRReader) Head(path string) ([]byte, error) {
	// Joined as bash joins them, never cleaned: a .. goes through the folder before it.
	full := r.Worktree + "/" + path
	if _, err := r.Store.Stat(full); err != nil {
		_, err := r.Store.Lstat(full)
		if errors.Is(err, fs.ErrNotExist) {
			return nil, ErrReaderAbsent
		}
		if err != nil {
			return nil, fmt.Errorf("cannot look up %s: %w", full, err)
		}
	}
	body, err := r.Store.ReadFile(full)
	if err != nil {
		return nil, fmt.Errorf("cannot read %s: %w", full, err)
	}
	return body, nil
}

// From is `board_read from <path>`: the old path of the first rename to path among Changes'
// lines, a line whose first tab-separated field starts with R and whose third is path, or "" when
// none is. A copy (C) leaves its source in place, so it is none. It never fails. awk compares the
// third field as a number when both look like one; a board path never does, so this compares text.
func (r BoardPRReader) From(path string) (string, error) {
	for _, line := range strings.Split(r.Changes, "\n") {
		f := strings.Split(line, "\t")
		if strings.HasPrefix(f[0], readerRenamed) && readerField(f, 2) == path {
			return readerField(f, 1), nil
		}
	}
	return "", nil
}

// Ref is `board_read ref`: origin/<base>, which open has fetched already. It never fails.
func (r BoardPRReader) Ref() (string, error) {
	return readerOrigin + r.BaseBranch, nil
}

// git runs git in the worktree and gives its stdout. A git that cannot start, runs past
// readerGitBound or exits non-zero is a failure, whose text is git's stderr or how it ended.
func (r BoardPRReader) git(args ...string) (string, error) {
	res, err := r.Repo.Run(iface.GitCall{Dir: r.Worktree, Bound: readerGitBound, Args: args})
	switch {
	case err != nil:
		return "", fmt.Errorf("git %s cannot start: %w", args[0], err)
	case res.TimedOut:
		return "", fmt.Errorf("git %s ran past %s", args[0], readerGitBound)
	case res.Code != 0:
		why := strings.TrimRight(res.Stderr, "\n")
		if why == "" {
			why = "git " + args[0] + " exited " + strconv.Itoa(res.Code)
		}
		return "", errors.New(why)
	}
	return res.Stdout, nil
}

// ReaderKept keeps a MergeReader's file list between runs, as merge_files kept it in the file merge_pr's
// local flist names. Load gives the answer Keep was last handed, or nothing when none was. Keep takes
// gh's answer once it reads as the PR's files. An error from either fails the read, as merge_files
// failed when it could not read or write its file.
type ReaderKept interface {
	Load() ([]byte, error)
	Keep(answer []byte) error
}

// MergeReader is merge_read: merge's reader of a PR on GitHub, the base at its base branch and the
// head at its pinned head, through merge.Contents. Use it through a pointer: it keeps the PR's file
// list once read, as merge_files keeps it in merge_pr's flist, so a merge reads the list at most once.
// With Kept set, the list outlasts the run too, so one merge that runs the guard's forms many times
// still reads it at most once.
type MergeReader struct {
	Host       iface.CodeHost
	Repo       iface.Repo
	ProjectDir string // PROJECT_DIR: the project's clone, which Ref fetches the base into
	GHRepo     string // repo: the PR's owner/name
	PR         string // n: the PR's number
	BaseBranch string // base: the branch the PR goes to
	HeadSHA    string // head: the PR's head as merge pinned it
	// Board is true when merge_pr's only is set (--board or --lead): the PR's files come from the PR
	// files API, every page. False is a story PR's route: the compare of <base>...<head>, so a push
	// after the pin cannot change what a 404 at the head, or a file's old name, reads as.
	Board bool
	// Wait is BASE_MOVED_WAIT, or the test's value bash reads in its place, in seconds: how long each
	// contents read and the fetch may take, 1 at least, and how long the file list's reads may take
	// in all.
	Wait int
	// ReadWait is MERGE_READ_WAIT, or the test's value bash reads in its place: the nap before the
	// file list is read again.
	ReadWait time.Duration
	// Sleep naps; clock.Sleep when nil.
	Sleep func(time.Duration)
	// Kept keeps the file list between runs; nil keeps it for this run alone.
	Kept ReaderKept

	files  any  // the file list as gh gave it, once read
	listed bool // whether files holds it
}

// Base is `merge_read base <path>`: path's bytes at the base branch. It is absent when gh's contents
// API answers 404, and a failure on any other error.
func (r *MergeReader) Base(path string) ([]byte, error) {
	return r.contents(path, r.BaseBranch)
}

// Head is `merge_read head <path>`: path's bytes at the pinned head. A 404 there is absent only for a
// path the PR removes or renames away (gone). For a path the PR keeps it is a failure: gh cannot
// read the head, as for a fork's, where every epic would read as deleted. A file list that cannot be
// read is a failure too.
func (r *MergeReader) Head(path string) ([]byte, error) {
	body, err := r.contents(path, r.HeadSHA)
	if !errors.Is(err, ErrReaderAbsent) {
		return body, err
	}
	gone, err := r.gone()
	if err != nil {
		return nil, err
	}
	if !slices.Contains(gone, path) {
		return nil, fmt.Errorf("gh finds no %s at the head, which the PR keeps", path)
	}
	return nil, ErrReaderAbsent
}

// From is `merge_read from <path>` (merge_from): the old path of the file the PR renamed to path,
// the first file listed with status renamed, path as its filename and a previous_filename that
// Python reads as true, or "" for none. A copy leaves its source in place, so it is none. A list
// that cannot be read, or an entry before that one which is no object, is a failure. A
// previous_filename that is no string is a failure too, where Python prints it; gh's API gives a
// string.
func (r *MergeReader) From(path string) (string, error) {
	entries, err := r.entries()
	if err != nil {
		return "", err
	}
	for _, f := range entries {
		o, ok := f.(pyjson.Object)
		if !ok {
			return "", errors.New("the PR's file list holds an entry that is no object")
		}
		if !readerIs(o, "status", "renamed") || !readerIs(o, "filename", path) {
			continue
		}
		prev, _ := o.Get("previous_filename")
		if !readerTrue(prev) {
			continue
		}
		s, ok := prev.(string)
		if !ok {
			return "", errors.New("a renamed file's previous_filename is no string")
		}
		return readerSubst(s), nil
	}
	return "", nil
}

// Ref is `merge_read ref`: it fetches the base into ProjectDir's origin/<base>, with the tags on it,
// within Wait and with no prompt for a credential, and names it. A fetch that fails says why in the
// error, the line merge_read prints: git's first line, or that it timed out.
func (r *MergeReader) Ref() (string, error) {
	name := readerOrigin + r.BaseBranch
	spec := "+refs/heads/" + r.BaseBranch + ":refs/remotes/" + name
	res, err := r.Repo.Run(iface.GitCall{Dir: r.ProjectDir, Env: []string{readerNoPrompt}, Bound: r.bound(),
		Args: []string{"fetch", "-q", "origin", spec}})
	switch {
	case err != nil:
		return "", fmt.Errorf("cannot fetch %s (%v)", name, err)
	case res.TimedOut:
		return "", fmt.Errorf("cannot fetch %s (the fetch timed out after %ds)", name, r.Wait)
	case res.Code != 0:
		why, _, _ := strings.Cut(readerSubst(res.Stdout+res.Stderr), "\n")
		if why == "" {
			why = readerFetchFailed
		}
		return "", fmt.Errorf("cannot fetch %s (%s)", name, why)
	}
	return name, nil
}

// bound is Wait as within bounds a command: 1 second at least.
func (r *MergeReader) bound() time.Duration {
	return time.Duration(max(r.Wait, 1)) * time.Second
}

// contents is pr_contents <repo> <ref> <path> <Wait>: ErrReaderAbsent for its 404, any other error
// for its failure.
func (r *MergeReader) contents(path, ref string) ([]byte, error) {
	cause := fmt.Errorf("gh api took over %ds", r.Wait)
	ctx, cancel := context.WithTimeoutCause(context.Background(), r.bound(), cause)
	defer cancel()
	body, err := merge.Contents(ctx, r.Host, r.GHRepo, path, ref)
	if errors.Is(err, merge.ErrContentsAbsent) {
		return nil, ErrReaderAbsent
	}
	if err != nil {
		return nil, err
	}
	return body, nil
}

// gone is merge_gone, as Head's grep -x reads its lines: each path the PR removes and each renamed
// file's old path. An entry that is no object, a removed one with no filename, or a path that is no
// string fails it, as each fails Python's join.
func (r *MergeReader) gone() ([]string, error) {
	entries, err := r.entries()
	if err != nil {
		return nil, err
	}
	var paths []string
	for _, f := range entries {
		o, ok := f.(pyjson.Object)
		if !ok {
			return nil, errors.New("the PR's file list holds an entry that is no object")
		}
		var name any = ""
		if readerIs(o, "status", "removed") {
			if name, ok = o.Get("filename"); !ok {
				return nil, errors.New("a removed file in the PR's file list has no filename")
			}
		}
		prev, _ := o.Get("previous_filename")
		for _, p := range []any{name, prev} {
			if !readerTrue(p) {
				continue
			}
			s, ok := p.(string)
			if !ok {
				return nil, errors.New("a path in the PR's file list is no string")
			}
			paths = append(paths, s)
		}
	}
	return strings.Split(readerSubst(strings.Join(paths, "\n")), "\n"), nil
}

// entries is the file list's entries as Python's for loop takes them (readerIter).
func (r *MergeReader) entries() ([]any, error) {
	files, err := r.list()
	if err != nil {
		return nil, err
	}
	return readerIter(files)
}

// list is merge_files: the PR's files as gh lists them, read once and kept. A story PR's are the
// compare of <base>...<head>'s files value; a --board PR's are every page of the PR files API, joined.
// An answer Kept holds from an earlier run is read in place of gh. A transient gh error
// (readerTransient, past the words holding a /) is read again after ReadWait, up to readerFileReads
// reads in all, every read within Wait of the first. Any other failure, the last read, the deadline,
// an answer Python cannot take apart, or a Kept that fails fails it, and nothing is kept.
func (r *MergeReader) list() (any, error) {
	if r.listed {
		return r.files, nil
	}
	if r.Kept != nil {
		kept, err := r.Kept.Load()
		if err != nil {
			return nil, fmt.Errorf("cannot read the files PR %s changes, as kept: %w", r.PR, err)
		}
		if len(kept) > 0 {
			return r.listFrom(kept)
		}
	}
	args := []string{"api", "--paginate", "--slurp", "repos/" + r.GHRepo + "/pulls/" + r.PR + "/files?per_page=100"}
	if !r.Board {
		base, err := readerQuote(r.BaseBranch)
		if err != nil {
			return nil, err
		}
		args = []string{"api", "repos/" + r.GHRepo + "/compare/" + base + "..." + r.HeadSHA}
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(r.Wait)*time.Second)
	defer cancel()
	var res iface.GhResult
	for i := 1; ; i++ {
		res = r.Host.Run(ctx, args...)
		if res.NoStart == nil && !res.CutShort && res.Signal == 0 && res.Exit == 0 {
			break
		}
		stderr := readerSlashWords.ReplaceAllString(string(res.Stderr), "")
		if res.CutShort || i >= readerFileReads || !readerTransient.MatchString(stderr) {
			return nil, fmt.Errorf("cannot list the files PR %s changes: %s", r.PR, readerGhEnd(res))
		}
		r.nap()
	}
	files, err := r.listFrom(res.Stdout)
	if err != nil || r.Kept == nil {
		return files, err
	}
	if err := r.Kept.Keep(res.Stdout); err != nil {
		r.files, r.listed = nil, false
		return nil, fmt.Errorf("cannot keep the files PR %s changes: %w", r.PR, err)
	}
	return files, nil
}

// listFrom takes gh's answer apart as the PR's files (readerFiles) and keeps them for this run.
func (r *MergeReader) listFrom(answer []byte) (any, error) {
	files, err := readerFiles(answer, r.Board)
	if err != nil {
		return nil, fmt.Errorf("cannot read the files PR %s changes: %w", r.PR, err)
	}
	r.files, r.listed = files, true
	return files, nil
}

// nap sleeps ReadWait, through Sleep when it is set.
func (r *MergeReader) nap() {
	if r.Sleep != nil {
		r.Sleep(r.ReadWait)
		return
	}
	clock.Sleep(r.ReadWait)
}

// readerFiles is merge_files' Python over gh's stdout, its NUL bytes dropped as $( ) drops them: the
// compare's d['files'], or every page's entries joined, [f for page in d for f in page].
func readerFiles(out []byte, board bool) (any, error) {
	d, err := pyjson.Decode(bytes.ReplaceAll(out, []byte{0}, nil))
	if err != nil {
		return nil, err
	}
	if !board {
		o, ok := d.(pyjson.Object)
		if !ok {
			return nil, errors.New("the compare's answer is no object")
		}
		files, ok := o.Get("files")
		if !ok {
			return nil, errors.New("the compare's answer has no files")
		}
		return files, nil
	}
	pages, err := readerIter(d)
	if err != nil {
		return nil, err
	}
	joined := []any{}
	for _, page := range pages {
		entries, err := readerIter(page)
		if err != nil {
			return nil, err
		}
		joined = append(joined, entries...)
	}
	return joined, nil
}

// readerIter is what Python's for loop takes from v: a list's items, an object's keys, a string's
// characters. Any other value is the TypeError Python raises.
func readerIter(v any) ([]any, error) {
	switch v := v.(type) {
	case []any:
		return v, nil
	case pyjson.Object:
		keys := make([]any, len(v))
		for i, m := range v {
			keys[i] = m.Key
		}
		return keys, nil
	case string:
		chars := []any{}
		for _, c := range v {
			chars = append(chars, string(c))
		}
		return chars, nil
	}
	return nil, fmt.Errorf("a %T in the PR's file list is not iterable", v)
}

// readerIs reports whether o's key holds the string want, as Python's o.get(key) == want does.
func readerIs(o pyjson.Object, key, want string) bool {
	v, _ := o.Get(key)
	s, ok := v.(string)
	return ok && s == want
}

// readerTrue is Python's truth of a decoded JSON value: null, false, 0, "" and an empty list or
// object are false. A BigInt is past int64, so never 0.
func readerTrue(v any) bool {
	switch v := v.(type) {
	case nil:
		return false
	case bool:
		return v
	case string:
		return v != ""
	case int64:
		return v != 0
	case float64:
		return v != 0
	case []any:
		return len(v) > 0
	case pyjson.Object:
		return len(v) > 0
	}
	return true
}

// readerQuote is Python's urllib.parse.quote(s, safe=""), which merge_files quotes the base with:
// s's bytes, each one outside readerQuoteSafe as %XX. A string that is not UTF-8 fails, as Python
// cannot encode it.
func readerQuote(s string) (string, error) {
	if !utf8.ValidString(s) {
		return "", fmt.Errorf("the base %q is not UTF-8", s)
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if c := s[i]; strings.IndexByte(readerQuoteSafe, c) >= 0 {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String(), nil
}

// readerSubst is s as bash's $( ) gives it back: its NUL bytes dropped and its trailing newlines cut.
func readerSubst(s string) string {
	return strings.TrimRight(strings.ReplaceAll(s, "\x00", ""), "\n")
}

// readerField is awk's $(i+1) over f: "" past the last field.
func readerField(f []string, i int) string {
	if i < len(f) {
		return f[i]
	}
	return ""
}

// readerGhEnd is how a gh run ended, for a failed list read's error: its stderr's last line, or why
// it stopped.
func readerGhEnd(res iface.GhResult) string {
	switch {
	case res.NoStart != nil:
		return "gh cannot start: " + res.NoStart.Error()
	case res.CutShort:
		return "the reads took over their time"
	}
	text := strings.TrimRight(string(res.Stderr), "\n")
	if i := strings.LastIndexByte(text, '\n'); i >= 0 {
		text = text[i+1:]
	}
	if text == "" {
		return "gh exited " + strconv.Itoa(res.Exit) + " and wrote nothing on stderr"
	}
	return text
}
