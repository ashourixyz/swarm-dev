package plugin

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/redscaresu/swarm-dev/internal/pyjson"
)

// The keys Repo reads: the top level's repository, and a repository object's url.
const (
	repositoryKey = "repository"
	urlKey        = "url"
)

// githubHost is the text a GitHub URL holds before the separator and owner/name, in this case only.
const githubHost = "github.com"

// gitSuffix is the ending a repository name may carry that Repo leaves off.
const gitSuffix = ".git"

// Python's str.lower maps U+0130 (capital I with a dot above) to i and a combining dot above, where
// Go's simple mapping gives a bare i, so a name that is not ASCII would read as one that is.
const (
	capitalDottedI = "\u0130"
	lowerDottedI   = "i\u0307"
)

// Repo returns the GitHub repo that the plugin.json text b names, as owner/name in lower case, and
// true; or "" and false. bash's plugin_repo (bin/lib/merge.sh) ran Python for it; this is that
// Python, rule for rule:
//
//	r = json.load(sys.stdin).get("repository")
//	u = r.get("url") if isinstance(r, dict) else r
//	m = re.search(r"github\.com[:/]([\w.-]+/[\w.-]+?)(?:\.git)?/*$", u if isinstance(u, str) else "")
//	sys.exit(m is None or print(m.group(1).lower()))
//
// b is read as json.loads reads a str (pyjson.Decode), so text that is not UTF-8 or not JSON
// answers false, as does a top level that is not an object. The repository is a string, or an
// object whose url is one; any other value, or none, answers false. In that string, the first place
// where github.com, then : or /, starts an owner/name that runs to the end wins (githubPath).
//
// The lower-casing is strings.ToLower's, with U+0130 mapped as Python maps it (lower).
//
// Two of Python's rules are not copied, and neither can change the answer for a name GitHub allows,
// which is ASCII. Go's Unicode tables stand in for Python's in \w. And str.lower gives the final
// small sigma for a capital sigma that ends a word, where lower gives the other small sigma; neither
// is ASCII. pyjson.Decode also nests up to its own depth, where Python's recursion limit stops sooner.
func Repo(b []byte) (string, bool) {
	top, err := pyjson.Decode(b)
	if err != nil {
		return "", false
	}
	obj, ok := top.(pyjson.Object)
	if !ok {
		return "", false
	}
	u, _ := obj.Get(repositoryKey)
	if r, isObj := u.(pyjson.Object); isObj {
		u, _ = r.Get(urlKey)
	}
	url, ok := u.(string)
	if !ok {
		return "", false
	}
	for i := 0; ; {
		at := strings.Index(url[i:], githubHost)
		if at < 0 {
			return "", false
		}
		after := i + at + len(githubHost)
		if after < len(url) && (url[after] == ':' || url[after] == '/') {
			if repo, found := githubPath(url[after+1:]); found {
				return lower(repo), true
			}
		}
		i += at + 1
	}
}

// lower is s lower-cased as Python's str.lower does it outside a final sigma: strings.ToLower, with
// U+0130 to i and a combining dot above, Python's one lower-case mapping to more than one character.
func lower(s string) string {
	return strings.ToLower(strings.ReplaceAll(s, capitalDottedI, lowerDottedI))
}

// githubPath is the regex's ([\w.-]+/[\w.-]+?)(?:\.git)?/*$ matched at the start of rest: an owner
// (a run of word characters), a /, and a name that runs to the end of rest, past any number of
// slashes and then one LF at most (Python's $). The owner run is as long as it can be, as the greedy
// + takes it. The name is the whole run after the /, less a .git it ends in when something is left
// before it, as the lazy +? takes it.
func githubPath(rest string) (string, bool) {
	owner := wordRun(rest)
	if owner == 0 || owner == len(rest) || rest[owner] != '/' {
		return "", false
	}
	tail := rest[owner+1:]
	n := wordRun(tail)
	if n == 0 {
		return "", false
	}
	if end := strings.TrimLeft(tail[n:], "/"); end != "" && end != "\n" {
		return "", false
	}
	name := tail[:n]
	if len(name) > len(gitSuffix) && strings.HasSuffix(name, gitSuffix) {
		name = name[:len(name)-len(gitSuffix)]
	}
	return rest[:owner] + "/" + name, true
}

// wordRun is how many bytes at the start of s are [\w.-] as Python reads a str pattern: an
// underscore, a dot, a hyphen, or a letter or number in Unicode. A byte that is not UTF-8, such as
// the WTF-8 of a lone surrogate, ends the run, as no surrogate is a letter or number in Python.
func wordRun(s string) int {
	n := 0
	for n < len(s) {
		r, size := utf8.DecodeRuneInString(s[n:])
		if r == utf8.RuneError && size == 1 {
			return n
		}
		if r != '_' && r != '.' && r != '-' && !unicode.IsLetter(r) && !unicode.IsNumber(r) {
			return n
		}
		n += size
	}
	return n
}
