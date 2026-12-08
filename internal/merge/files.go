package merge

// The Python ci_gate's files and files-status modes, with pr_files, and workflows, which expected and
// pr_expected read (the Python ci_gate's lines 546-604, and the files arm), over hostCalls' gh and docs.
// The binary's _ci-gate entry runs them.
//
// Where Python prints an exception's own text (json.loads' error, a KeyError's or TypeError's repr
// after "unreadable files for #<n>: ", str.join's TypeError), the Go prints its own words: the case
// files want each side's line apart.

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

func init() {
	registerMode("files", filesMode(false))
	registerMode("files-status", filesMode(true))
}

// filesNone is the files arm's Err when pr_files gives None or no path.
const filesNone = "gh listed no files, or fewer than the PR changes"

// filesSafe are the bytes Python's urllib.parse.quote leaves as they are besides letters and digits.
const filesSafe = "_.-~"

// Where each of the files modes' arguments sits after <owner/repo>.
const (
	filesPRArg = iota
	filesChangedArg
	filesBaseArg
	filesSHAArg
	filesHoldArg
)

// filesCall is what prFiles reads: PR n of repo, which changes changed files (Python's int, as pyInt
// gives it), each line "<status> <path>" with status. With sha, the files of base...sha instead. With
// held, hold is the seconds between reads, and sleep waits them out.
type filesCall struct {
	repo, n   string
	changed   Int
	status    bool
	base, sha string
	held      bool
	hold      float64
	sleep     func(time.Duration)
}

// filesMode is the Python ci_gate's files arm, `files|files-status <owner/repo> <pr> <changed> [<base>
// <sha> [<hold>]]`: the paths prFiles gives, one a line, exit 0. Python reads <pr>, then <changed>
// with int(), then <hold> with float(), so a missing argument or a number refused is the error of the
// first one that fails. No path, or None, is the Err filesNone.
func filesMode(status bool) Mode {
	return func(d Deps, repo string, args []string) (int, error) {
		if len(args) <= filesChangedArg {
			return 0, errors.New(indexOut)
		}
		changed, err := pyInt(args[filesChangedArg])
		if err != nil {
			return 0, err
		}
		c := filesCall{repo: repo, n: args[filesPRArg], changed: Int(changed), status: status, sleep: d.Sleep}
		if len(args) > filesBaseArg {
			c.base = args[filesBaseArg]
		}
		if len(args) > filesSHAArg {
			c.sha = args[filesSHAArg]
		}
		if len(args) > filesHoldArg {
			if c.hold, err = pyFloatStr(args[filesHoldArg]); err != nil { // outcome-scan: ok ci_gate's command line, no file's columns
				return 0, err
			}
			c.held = true
		}
		items, known, err := hostCalls{d.Host}.prFiles(context.Background(), c)
		if err != nil {
			return 0, err
		}
		if !known || len(items) == 0 {
			return 0, errf("%s", filesNone)
		}
		lines := make([]string, len(items))
		for i, p := range items {
			s, ok := p.(string)
			if !ok {
				return 0, fmt.Errorf("the list holds a path that is not a string: %s", Repr(p))
			}
			lines[i] = s
		}
		// The lines are the answer; a stdout that cannot take them cannot be told so either.
		_, _ = fmt.Fprintln(d.Stdout, strings.Join(lines, "\n"))
		return 0, nil
	}
}

// prFiles is the Python ci_gate's pr_files: every path PR n changes, a renamed file's old one too, as
// json.loads gave each, or known false (Python's None) when the list does not hold changed files.
// The PR files API lists them all, page by page. With c.sha, the compare of base...sha lists them
// instead (filesCompare). With c.status, each is the string "<status> <path>", the status empty when
// GitHub gives none. A path that is empty or null is left out. An entry that is not an object with a
// filename is the Err "unreadable files for #<n>: <why>".
func (h hostCalls) prFiles(ctx context.Context, c filesCall) ([]any, bool, error) {
	var got []any
	if c.sha != "" {
		list, err := h.filesCompare(ctx, c)
		if err != nil {
			return nil, false, err
		}
		got = list
	} else {
		pages, err := h.docs(ctx, "repos/"+c.repo+"/pulls/"+c.n+"/files?per_page=100")
		if err != nil {
			return nil, false, err
		}
		for _, d := range pages {
			page, ok := d.([]any)
			if !ok {
				return nil, false, errf("unreadable files for #%s", c.n)
			}
			got = append(got, page...)
		}
	}
	if Int(strconv.Itoa(len(got))) != c.changed {
		return nil, false, nil
	}
	items := []any{}
	for i, f := range got {
		o, ok := f.(*Object)
		if !ok {
			return nil, false, errf("unreadable files for #%s: entry %d is %s, not an object", c.n, i+1, Repr(f))
		}
		name, ok := o.Get("filename")
		if !ok {
			return nil, false, errf("unreadable files for #%s: entry %d has no filename", c.n, i+1)
		}
		status := ""
		if st := pyGet(o, "status"); pyTruthy(st) {
			status = Str(st)
		}
		for _, p := range []any{name, pyGet(o, "previous_filename")} {
			switch {
			case !pyTruthy(p):
			case c.status:
				items = append(items, status+" "+Str(p))
			default:
				items = append(items, p)
			}
		}
	}
	return items, true, nil
}

// filesCompare is pr_files' compare form: the files list of base...sha, the PR's files at that head
// whatever head it has now, read once, or with c.held up to readTries times while gh fails with a
// transient error, c.hold seconds apart. With c.held it fails before any read when the compare cannot
// list every file (over compareFiles, or none), and after it when the list does not hold changed
// files. An answer whose files is not a list is an Err. An answer json.loads refuses, or one that is
// not an object, is an error that is not an Err, as Python's ValueError and AttributeError are not
// ones, and is not read again.
func (h hostCalls) filesCompare(ctx context.Context, c filesCall) ([]any, error) {
	short := cutRunes(c.sha, shortSHA)
	switch {
	case c.held && below(compareFiles, c.changed):
		return nil, errf("the compare of %s with %s lists at most %d files, and the PR changes %s, so it cannot list them all",
			c.base, short, compareFiles, c.changed)
	case c.held && c.changed == "0":
		return nil, errf("the PR changes no file")
	}
	base, err := pyQuote(c.base)
	if err != nil {
		return nil, err
	}
	path := "repos/" + c.repo + "/compare/" + base + "..." + c.sha
	tries := 1
	if c.held {
		tries = readTries
	}
	var got any
	for try := 1; ; try++ {
		out, err := h.gh(ctx, "api", path)
		if err == nil {
			if got, err = filesOf(path, out); err != nil {
				return nil, err
			}
			break
		}
		var failed *Err
		if !errors.As(err, &failed) || try == tries || !transient.MatchString(ghWords(err)) {
			return nil, err
		}
		wait, err := sleepLength(c.hold)
		if err != nil {
			return nil, err
		}
		c.sleep(wait)
	}
	list, ok := got.([]any)
	if !ok {
		return nil, errf("unreadable files for %s...%s", c.base, short)
	}
	if c.held && Int(strconv.Itoa(len(list))) != c.changed {
		return nil, errf("the compare of %s with %s lists %d of the %s files the PR changes", c.base, short, len(list), c.changed)
	}
	return list, nil
}

// filesOf is json.loads(out).get("files") on the compare's answer for path: nil (None) when it has
// no files. Text json.loads refuses, and an answer that is not an object, is an error that is not an
// Err.
func filesOf(path, out string) (any, error) {
	v, err := Loads(out)
	if err != nil {
		return nil, fmt.Errorf("gh api %s: %w", path, err)
	}
	o, ok := v.(*Object)
	if !ok {
		return nil, fmt.Errorf("gh api %s: its answer, of type %s, is not an object", path, pyTypeName(v))
	}
	return pyGet(o, "files"), nil
}

// pyQuote is Python's urllib.parse.quote(s, safe=""): each of s's UTF-8 bytes but a letter, a digit
// and filesSafe's as %XX, in capitals, so a / is quoted too. Bytes that are not UTF-8 are argv's
// surrogateescape characters to Python, which its strict UTF-8 cannot encode: a UnicodeEncodeError,
// an error that is not an Err.
func pyQuote(s string) (string, error) {
	if !utf8.ValidString(s) {
		return "", fmt.Errorf("%s is not UTF-8, so it cannot be quoted", Repr(s))
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if c := s[i]; isAlnum(c) || strings.IndexByte(filesSafe, c) >= 0 {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String(), nil
}

// workflowFile is one workflow file workflows read: its path as the listing gave it, a value as
// json.loads gives one, and its text.
type workflowFile struct {
	path any
	text string
}

// workflows is the Python ci_gate's workflows: each .yml or .yaml file in .github/workflows at sha, read raw,
// in the listing's order, and none when a 404 says there is no such folder. A listing that cannot be
// read is the Err "unreadable .github/workflows listing at <sha>: <why>"; any other failed read is
// passed on as it is.
func (h hostCalls) workflows(ctx context.Context, repo, sha string) ([]workflowFile, error) {
	out, err := h.gh(ctx, "api", "repos/"+repo+"/contents/.github/workflows?ref="+sha)
	var failed *Err
	switch {
	case errors.As(err, &failed) && strings.Contains(failed.Error(), "HTTP 404"):
		return nil, nil
	case err != nil:
		return nil, err
	}
	paths, err := workflowPaths(out)
	switch {
	case errors.Is(err, ErrTooDeep): // Python's RecursionError, which its except arm does not catch
		return nil, err
	case err != nil:
		return nil, errf("unreadable .github/workflows listing at %s: %s", cutRunes(sha, shortSHA), err)
	}
	files := make([]workflowFile, 0, len(paths))
	for _, p := range paths {
		text, err := h.gh(ctx, "api", "-H", "Accept: application/vnd.github.raw", "repos/"+repo+"/contents/"+Str(p)+"?ref="+sha)
		if err != nil {
			return nil, err
		}
		files = append(files, workflowFile{path: p, text: text})
	}
	return files, nil
}

// workflowPaths is the path of each entry of the listing out whose type is "file" and whose name
// ends .yml or .yaml, as Python's loop over json.loads(out) reads them: a list's items, an object's
// keys or a string's characters. Any entry it reads that is not an object with the keys it reads,
// and a name that is not a string, is an error, as Python's KeyError, TypeError and AttributeError
// are.
func workflowPaths(out string) ([]any, error) {
	v, err := Loads(out)
	if err != nil {
		return nil, err
	}
	var entries []any
	switch v.(type) {
	case []any, *Object, string:
		entries, _ = pyIter(v) // the three types it iterates
	default:
		return nil, fmt.Errorf("%s is not iterable", Repr(v))
	}
	var paths []any
	for i, e := range entries {
		o, ok := e.(*Object)
		if !ok {
			return nil, fmt.Errorf("entry %d is %s, not an object", i+1, Repr(e))
		}
		kind, ok := o.Get("type")
		if !ok {
			return nil, fmt.Errorf("entry %d has no type", i+1)
		}
		if !isStr(kind, "file") {
			continue
		}
		name, ok := o.Get("name")
		if !ok {
			return nil, fmt.Errorf("entry %d has no name", i+1)
		}
		s, ok := name.(string)
		if !ok {
			return nil, fmt.Errorf("entry %d's name is %s, not a string", i+1, Repr(name))
		}
		if !strings.HasSuffix(s, ".yml") && !strings.HasSuffix(s, ".yaml") {
			continue
		}
		path, ok := o.Get("path")
		if !ok {
			return nil, fmt.Errorf("entry %d has no path", i+1)
		}
		paths = append(paths, path)
	}
	return paths, nil
}
