// Package ghrest gives a gh read of a PR, a PR list or a repo, which spends GraphQL's budget inside
// gh, its REST form: the arguments of one `gh api` call that prints the same answer. A call it does not
// know for sure has no form, and the caller runs it as it is. OpenPRs (openprs.go) is the one read that
// takes more than one call, and it alone runs gh, through the caller's host. Nothing here reads a variable.
package ghrest

import (
	"cmp"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

const (
	ghrestHost = "github.com"
	// ghrestLimit is gh pr list's own --limit.
	ghrestLimit = "30"
	// ghrestPage is the most rows REST gives on one page.
	ghrestPage = 100
	// ghrestStory starts the name of a story's branch, which is in the repo itself.
	ghrestStory = "story/"
)

// Read is one gh call, and what gh would take its repo from.
type Read struct {
	Args    []string // gh's arguments, such as pr view 7 --json state
	GHHost  string   // GH_HOST's value
	GHRepo  string   // GH_REPO's value
	Default string   // the repo of a call that names none, in a form -R takes; empty for none
}

// ghrestFlags gives each command's flags, all of which take a value, by their one long name.
var ghrestFlags = map[string]map[string]string{
	"pr view": {"--json": "json", "--jq": "jq", "-q": "jq", "--repo": "repo", "-R": "repo"},
	"pr list": {"--json": "json", "--jq": "jq", "-q": "jq", "--repo": "repo", "-R": "repo",
		"--state": "state", "-s": "state", "--head": "head", "-H": "head", "--limit": "limit", "-L": "limit"},
	"repo view": {"--json": "json", "--jq": "jq", "-q": "jq"},
}

// ghrestSlug is the <owner>/<repo> of a pattern.
const ghrestSlug = `[A-Za-z0-9][A-Za-z0-9_-]*/[A-Za-z0-9._-]+`

// The forms of a repo and a PR, each on github.com alone, and the names no repo can have: . and .. would
// climb the path, and gh takes a last .git off a URL alone.
var (
	ghrestPlainRE = regexp.MustCompile(`^(?:github\.com/)?(` + ghrestSlug + `)$`)
	ghrestURLRE   = regexp.MustCompile(`^(?:https://github\.com/|git@github\.com:)(` + ghrestSlug + `?)(?:\.git)?/?$`)
	ghrestPRRE    = regexp.MustCompile(`^(?:https://github\.com/(` + ghrestSlug + `)/pull/)?([1-9][0-9]{0,9})$`)
	ghrestNoneRE  = regexp.MustCompile(`/(?:\.|\.\.|.*\.git)$`)
)

// Args is the arguments of the gh api call that answers r, and false when r has no REST form known to
// give the same answer. The call fails, so that the caller runs r itself, where REST's answer may be
// cut or lacks a field.
func Args(r Read) ([]string, bool) {
	if len(r.Args) < 2 || r.GHRepo != "" || (r.GHHost != "" && r.GHHost != ghrestHost) {
		return nil, false
	}
	cmd := r.Args[0] + " " + r.Args[1]
	words, flags, ok := ghrestParse(r.Args[2:], ghrestFlags[cmd])
	if !ok {
		return nil, false
	}
	var path, filter string
	switch cmd {
	case "pr view":
		path, filter, ok = ghrestPR(words, flags, r.Default)
	case "pr list":
		path, filter, ok = ghrestList(words, flags, r.Default)
	case "repo view":
		path, filter, ok = ghrestRepo(words, flags, r.Default)
	default:
		ok = false
	}
	if !ok {
		return nil, false
	}
	// tojson prints the object as --json alone does: gh's --jq would write its <, > and & as \u escapes.
	return []string{"api", path, "--jq", filter + " | " + cmp.Or(flags["jq"], "tojson")}, true
}

// ghrestParse splits args into words and the flags of known, by long name. It is false for any other
// flag, one given twice, and an empty or missing value.
func ghrestParse(args []string, known map[string]string) (words []string, flags map[string]string, ok bool) {
	flags = map[string]string{}
	for i := 0; i < len(args); i++ {
		if !strings.HasPrefix(args[i], "-") {
			words = append(words, args[i])
			continue
		}
		name := known[args[i]]
		if i++; name == "" || flags[name] != "" || i == len(args) || strings.TrimSpace(args[i]) == "" {
			return nil, nil, false
		}
		flags[name] = args[i]
	}
	return words, flags, true
}

// ghrestPR is the form of pr view: one PR, by its number or URL. A URL's repo wins over -R, as in gh.
func ghrestPR(words []string, flags map[string]string, repo string) (path, filter string, ok bool) {
	if len(words) != 1 {
		return "", "", false
	}
	pr := ghrestPRRE.FindStringSubmatch(words[0])
	if pr == nil {
		return "", "", false
	}
	if named, has := flags["repo"]; has {
		if repo, ok = ghrestName(named); !ok {
			return "", "", false
		}
	}
	if pr[1] != "" {
		repo = pr[1]
	}
	repo, ok = ghrestName(repo)
	if !ok {
		return "", "", false
	}
	filter, ok = Object(flags["json"], RowFields, PROnlyFields)
	return "repos/" + repo + "/pulls/" + pr[2], filter, ok
}

// ghrestList is the form of pr list: one page of PRs, newest first in both forms. A full page fails
// the filter, since the list may go on. A head is matched on the open list's rows: REST's own head=
// finds no fork's PR, so another state's answer could differ. The one list by head= is ghrestStates's.
func ghrestList(words []string, flags map[string]string, repo string) (path, filter string, ok bool) {
	if named, has := flags["repo"]; has {
		repo = named
	}
	repo, ok = ghrestName(repo)
	row, known := Object(flags["json"], RowFields)
	if !ok || !known || len(words) != 0 {
		return "", "", false
	}
	limit, err := strconv.Atoi(cmp.Or(flags["limit"], ghrestLimit))
	if err != nil || limit < 1 || flags["limit"] != "" && flags["limit"] != strconv.Itoa(limit) {
		return "", "", false
	}
	state, keep := cmp.Or(flags["state"], "open"), ""
	query := state
	switch state {
	case "open", "all", "closed": // gh's closed holds the merged ones too, as REST's does
	case "merged":
		query, keep = "closed", "select(.merged_at) | "
	default:
		return "", "", false
	}
	some := ""
	if head, has := flags["head"]; has {
		name, err := json.Marshal(head)
		states := ghrestStates(head, state, flags["json"])
		if err != nil || state != "open" && !states || !utf8.ValidString(head) {
			return "", "", false
		}
		keep = "select(.head.ref == " + string(name) + ") | "
		if states {
			owner, _, _ := strings.Cut(repo, "/")
			query += "&head=" + url.QueryEscape(owner+":"+head)
			some = ` | if length == 0 then error("no PR by head=: the repo may have moved") else . end`
		}
	}
	return fmt.Sprintf("repos/%s/pulls?state=%s&per_page=%d", repo, query, ghrestPage),
		fmt.Sprintf(`(if length >= %d then error("a full page: the list may go on") else [.[] | %s%s][:%d]%s end)`,
			ghrestPage, keep, row, limit, some), true
}

// ghrestStates reports whether a list by head asks for the states alone of all the PRs of a story's
// branch, which REST's head= finds, as that branch is in the repo itself. GitHub gives an empty list, and
// no error, for a repo that has moved to another owner, so an empty one fails the filter: taken as it is,
// it would say that a merged branch has no PR.
func ghrestStates(head, state, fields string) bool {
	return state == "all" && fields == "state" && strings.HasPrefix(head, ghrestStory)
}

// ghrestRepo is the form of repo view.
func ghrestRepo(words []string, flags map[string]string, repo string) (path, filter string, ok bool) {
	if len(words) > 1 {
		return "", "", false
	}
	if len(words) == 1 {
		repo = words[0]
	}
	repo, ok = ghrestName(repo)
	if !ok {
		return "", "", false
	}
	filter, ok = Object(flags["json"], RepoFields)
	return "repos/" + repo, filter, ok
}

// ghrestName is the <owner>/<repo> that s names on github.com.
func ghrestName(s string) (string, bool) {
	m := ghrestPlainRE.FindStringSubmatch(s)
	if m == nil {
		m = ghrestURLRE.FindStringSubmatch(s)
	}
	if m == nil || ghrestNoneRE.MatchString(m[1]) {
		return "", false
	}
	return m[1], true
}
