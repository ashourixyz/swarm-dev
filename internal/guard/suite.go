package guard

import (
	"path"
	"regexp"
	"strings"
)

// The word readers the guard's rules share, as hooks/merge-guard.sh's Python has them: the words before
// a command (ASSIGNMENT, OPENERS, LEADS), os.path.basename's rule, the folder a path names (at), the
// command behind wrappers (unwrap) and git's own options (git_args). A folder is a path, or "" where the
// Python's is None, a folder the guard cannot tell: the Python's folders are never empty, as realpath and
// normpath give none.

// suiteAssignment is a word that sets a variable (FOO=1), read from the word's start (ASSIGNMENT).
var suiteAssignment = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*=`)

// suiteOpeners are the words that can start a line before its command (OPENERS).
var suiteOpeners = map[string]bool{"do": true, "then": true, "else": true}

// suiteLeads are the words before a command in a condition or a group too (LEADS): suiteOpeners and these.
var suiteLeads = map[string]bool{
	"do": true, "then": true, "else": true, "while": true, "until": true, "!": true, "if": true, "elif": true, "{": true,
}

// suiteWrappers run the command after their options (WRAPPERS).
var suiteWrappers = map[string]bool{"env": true, "exec": true, "nohup": true, "time": true, "timeout": true}

// suiteWrapperValues are the wrappers' options that take the next word as their value (WRAPPER_VALUES).
var suiteWrapperValues = map[string]bool{
	"-a": true, "-u": true, "--unset": true, "-S": true, "--split-string": true, "-k": true, "--kill-after": true,
	"-s": true, "--signal": true,
}

// suiteWrapperDirs are env's options whose value is the folder the command runs in (WRAPPER_DIRS).
var suiteWrapperDirs = map[string]bool{"-C": true, "--chdir": true}

// suiteDuration is timeout's duration before its command (DURATION). Python's \d is any Unicode
// decimal digit, \p{Nd}.
var suiteDuration = regexp.MustCompile(`^\p{Nd}+(\.\p{Nd}+)?[smhd]?$`)

// suiteGitValues are git's own options that take the next word as their value (GIT_VALUES).
var suiteGitValues = map[string]bool{
	"-C": true, "-c": true, "--git-dir": true, "--work-tree": true, "--namespace": true, "--super-prefix": true,
	"--config-env": true, "--attr-source": true,
}

// suiteVar is a $name or ${name} that os.path.expandvars reads, its \w ASCII as re.ASCII makes it.
var suiteVar = regexp.MustCompile(`\$([A-Za-z0-9_]+|\{[^}]*\})`)

// suiteBase is os.path.basename's rule: the part of p after its last slash, so "gh/" and "" give "",
// where path.Base gives "gh" and ".".
func suiteBase(p string) string {
	return p[strings.LastIndex(p, "/")+1:]
}

// suiteJoin is os.path.join for two parts: b when it is absolute, else a and b with a slash between
// them unless a is empty or ends in one.
func suiteJoin(a, b string) string {
	switch {
	case strings.HasPrefix(b, "/"):
		return b
	case a == "" || strings.HasSuffix(a, "/"):
		return a + b
	}
	return a + "/" + b
}

// suiteNorm is os.path.normpath: path.Clean, but a path that starts with exactly two slashes keeps both,
// as POSIX lets them mean something of their own.
func suiteNorm(p string) string {
	if strings.HasPrefix(p, "//") && !strings.HasPrefix(p, "///") {
		return "/" + path.Clean(p)
	}
	return path.Clean(p)
}

// suiteReader reads where a command runs and what it runs, as the Python's at, unwrap and git_args do.
// The wiring fills its lookups, since a rules package reads no environment and no user database.
type suiteReader struct {
	Env      func(name string) (string, bool) // the environment's value of name, as os.LookupEnv gives it
	UserHome func(name string) (string, bool) // a user's home, this user's for ""; false for a name the user database lacks
}

// at is p from folder d, with ~ and $VARs expanded as os.path.expanduser and then expandvars do, made
// normal as os.path.normpath does. It is "" when that cannot be told: a $ or a backtick is left, or a
// relative path meets a folder this cannot tell.
func (r suiteReader) at(d, p string) string {
	p = r.vars(r.home(p))
	if strings.ContainsAny(p, "$`") || (d == "" && !strings.HasPrefix(p, "/")) {
		return ""
	}
	if d == "" {
		d = "/"
	}
	return suiteNorm(suiteJoin(d, p))
}

// home is os.path.expanduser: a leading ~ is HOME, or with HOME unset this user's home; ~name is that
// user's home. A user the lookup does not know leaves p as written, so the ~ stays in the path.
func (r suiteReader) home(p string) string {
	if !strings.HasPrefix(p, "~") {
		return p
	}
	i := strings.Index(p[1:], "/") + 1
	if i == 0 {
		i = len(p)
	}
	name := p[1:i]
	h, ok := "", false
	if name == "" {
		h, ok = r.Env("HOME")
	}
	if !ok {
		h, ok = r.UserHome(name)
	}
	if !ok {
		return p
	}
	if out := strings.TrimRight(h, "/") + p[i:]; out != "" {
		return out
	}
	return "/"
}

// vars is os.path.expandvars: each $name and ${name} the environment holds is its value, and the rest
// stay as written. A value is never read again for a $ of its own.
func (r suiteReader) vars(p string) string {
	for i := 0; ; {
		m := suiteVar.FindStringSubmatchIndex(p[i:])
		if m == nil {
			return p
		}
		start, end, name := i+m[0], i+m[1], p[i+m[2]:i+m[3]]
		if strings.HasPrefix(name, "{") && strings.HasSuffix(name, "}") {
			name = name[1 : len(name)-1]
		}
		value, ok := r.Env(name)
		if !ok {
			i = end
			continue
		}
		p, i = p[:start]+value+p[end:], start+len(value)
	}
}

// unwrap is where words, one simple command run from d, start the command they run, and the folder it
// runs in: it reads past assignments and suiteLeads, then past suiteWrappers with their options and values
// (env -u X, timeout -k 10 600), following env's -C and --chdir. The index is at most len(words): where
// the Python's runs past the end (env -u with no value), this gives len(words), which every caller of
// the Python's reads the same way.
func (r suiteReader) unwrap(d string, words []string) (string, int) {
	k := 0
	for k < len(words) && (suiteAssignment.MatchString(words[k]) || suiteLeads[words[k]]) {
		k++
	}
	for k < len(words) && suiteWrappers[suiteBase(words[k])] {
		d, k = r.options(d, words, k+1, suiteBase(words[k]) == "timeout")
	}
	return d, min(k, len(words))
}

// options reads past one wrapper's options and values from words[k], and past its assignments and, for
// timeout, its duration. It gives the folder env's -C and --chdir move d to and the index of the first
// word it does not read, which can pass len(words) after a value option at the end.
func (r suiteReader) options(d string, words []string, k int, timeout bool) (string, int) {
	for k < len(words) {
		w := words[k]
		name, value, eq := strings.Cut(w, "=")
		switch {
		case suiteWrapperDirs[w] && k+1 < len(words):
			d, k = r.at(d, words[k+1]), k+2
		case suiteWrapperDirs[name] && eq:
			d, k = r.at(d, value), k+1
		case suiteWrapperValues[w]:
			k += 2
		case strings.HasPrefix(w, "-") || suiteAssignment.MatchString(w) || (timeout && suiteDuration.MatchString(w)):
			k++
		default:
			return d, k
		}
	}
	return d, k
}

// gitArgs is git_args: of git's words (those after git), the folder it runs in (d, or where each -C
// moves it through at), the words from its subcommand on, and its own options before that as given. An
// option in suiteGitValues takes the next word as its value, unless = joins it.
func (r suiteReader) gitArgs(d string, words []string) (string, []string, []string) {
	k := 0
	for k < len(words) && strings.HasPrefix(words[k], "-") {
		if words[k] == "-C" && k+1 < len(words) {
			d = r.at(d, words[k+1])
		}
		if suiteGitValues[words[k]] {
			k++
		}
		k++
	}
	k = min(k, len(words))
	return d, words[k:], words[:k]
}
