package ghshim

import (
	"bytes"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// Call is one gh call as the shim logs it. The caller passes each variable's value, "" for unset.
type Call struct {
	Args   []string // gh's arguments, as the shim got them
	Caller string   // the gh-caller variable's value, which names the agent ahead of Agent
	Agent  string   // the agent variable's value
	Via    string   // the gh-via variable's value: the swarm.sh command that made the call
	Free   bool     // a conditional read GitHub answered 304 and the shim served from its kept answer
	Code   int      // the exit code the shim exits with
}

var (
	// wordRE is a subcommand word the log names; any other argument logs as ?.
	wordRE = regexp.MustCompile(`^[a-z][a-z-]*$`)
	// pathRE is an API path the log names, its segments then cut; any other logs as ?.
	pathRE = regexp.MustCompile(`^[A-Za-z0-9_.{}/-]+$`)
	// controlRE is what agent and via must not carry into a tab-separated line.
	controlRE = regexp.MustCompile("[\t\n\r]")
)

// valueFlags are gh api's flags that take a value, which the path search skips with it.
var valueFlags = map[string]bool{
	"-X": true, "--method": true, "-H": true, "--header": true, "-f": true, "--raw-field": true,
	"-F": true, "--field": true, "--input": true, "-q": true, "--jq": true, "-t": true,
	"--template": true, "--cache": true, "--hostname": true, "-p": true, "--preview": true,
}

// grouped are the commands whose second word the log names too.
var grouped = map[string]bool{
	"pr": true, "issue": true, "repo": true, "project": true, "run": true, "workflow": true,
	"release": true, "gist": true, "auth": true, "search": true, "secret": true, "variable": true,
	"label": true, "cache": true, "codespace": true, "config": true, "extension": true,
	"gpg-key": true, "ssh-key": true, "org": true, "ruleset": true, "attestation": true, "alias": true,
}

// free are the subcommands that spend neither budget: local commands, auth's own (a token, git's
// credential helper) and the rate limit itself. config, alias and search (a limit of its own) are
// free whatever their second word.
var free = map[string]bool{
	"completion": true, "browse": true, "help": true, "version": true, "gh": true,
	"extension list": true, "extension remove": true, "auth token": true,
	"auth git-credential": true, "auth setup-git": true, "api rate_limit": true,
}

// LogLine gives the shim's log line for c, without its newline, timed by internal/clock in UTC:
// time, agent, via, subcommand, budget, many and exit code, tab-separated, as bin/gh-shim/gh
// writes it. Nothing past the subcommand and the API path is in it, so no token, body or header.
func LogLine(c Call) (string, error) {
	now, err := clock.UTCNow()
	if err != nil {
		return "", err
	}
	return logLineAt(now, c), nil
}

// logLineAt is LogLine at now.
func logLineAt(now time.Time, c Call) string {
	sub, budget, many := subcommand(c.Args)
	if c.Free {
		budget, many = "304", "-" // a 304: one request, which spends no budget
	}
	agent := c.Caller
	if agent == "" {
		agent = orDash(c.Agent)
	}
	return strings.Join([]string{
		now.UTC().Format("2006-01-02T15:04:05Z"),
		controlRE.ReplaceAllString(agent, " "),
		controlRE.ReplaceAllString(orDash(c.Via), " "),
		sub, budget, many, strconv.Itoa(c.Code),
	}, "\t")
}

// orDash is v, or - for an empty one, as bash's ${v:--} gives.
func orDash(v string) string {
	if v == "" {
		return "-"
	}
	return v
}

// subcommand gives args' subcommand, the budget it spends (graphql, rest or none) and many
// (paginate or watch for a run of many requests, else -).
func subcommand(args []string) (sub, budget, many string) {
	many = "-"
	var help, ver bool
	for _, a := range args {
		switch a {
		case "--paginate":
			many = "paginate"
		case "--watch":
			many = "watch"
		case "--help", "-h":
			help = true
		case "--version":
			ver = true
		}
	}
	sub, rest := word(args)
	budget = "rest"
	if sub == "?" && ver {
		sub = "version"
	}
	if len(args) == 0 {
		sub = "gh"
	}
	switch {
	case sub == "api":
		var path string
		path, budget = apiPath(rest)
		sub = "api " + path
	case sub == "status":
		budget = "graphql"
	case grouped[sub]:
		second, _ := word(rest)
		sub += " " + second
		budget = groupBudget(sub)
		if sub == "run watch" {
			many = "watch"
		}
	}
	if free[sub] || help || strings.HasPrefix(sub, "config ") || strings.HasPrefix(sub, "alias ") ||
		strings.HasPrefix(sub, "search ") {
		budget = "none"
	}
	return sub, budget, many
}

// groupBudget is a grouped subcommand's budget.
// ponytail: pr (but pr diff, a REST download), issue, repo, project and label list go through
// GraphQL and the rest through REST, gh 2.x's split as a rule of thumb; a gh that moves one shows as
// the wrong budget.
func groupBudget(sub string) string {
	if sub == "pr diff" {
		return "rest"
	}
	for _, g := range []string{"pr ", "issue ", "repo ", "project "} {
		if strings.HasPrefix(sub, g) {
			return "graphql"
		}
	}
	if sub == "label list" {
		return "graphql"
	}
	return "rest"
}

// word gives the first of args that is not a flag, -R or --repo's value skipped with it, and the
// args after it. The word is ? when it is not a plain lowercase word, or when there is none, so no
// argument is logged.
func word(args []string) (string, []string) {
	value := false
	for i, a := range args {
		if value {
			value = false
			continue
		}
		if a == "-R" || a == "--repo" {
			value = true
			continue
		}
		if strings.HasPrefix(a, "-") {
			continue
		}
		if wordRE.MatchString(a) {
			return a, args[i+1:]
		}
		return "?", args[i+1:]
	}
	return "?", nil
}

// apiPath gives the path of gh api's args (those after api) as the log names it, and its budget:
// a full URL cut to its path (a GHES host's /api/v3/ and /api/ prefixes too), the query dropped,
// and each segment holding a digit as :id; ? for none, or one with any other character.
func apiPath(args []string) (string, string) {
	path := ""
	for i := 0; i < len(args); i++ {
		a := args[i]
		if valueFlags[a] {
			i++ // a flag missing its value ends the search with no path
			continue
		}
		if !strings.HasPrefix(a, "-") {
			path = a
			break
		}
	}
	if _, after, ok := strings.Cut(path, "://"); ok {
		path = after
		if _, p, ok := strings.Cut(path, "/"); ok {
			path = p
		}
		path = strings.TrimPrefix(path, "api/v3/")
		if strings.HasPrefix(path, "api/graphql") {
			path = strings.TrimPrefix(path, "api/")
		}
	}
	path, _, _ = strings.Cut(path, "?")
	path = strings.TrimPrefix(path, "/")
	if path == "graphql" {
		return path, "graphql"
	}
	if !pathRE.MatchString(path) {
		return "?", "rest"
	}
	segs := strings.Split(path, "/")
	if segs[len(segs)-1] == "" {
		segs = segs[:len(segs)-1] // bash's read -a drops one trailing empty field
	}
	for i, s := range segs {
		if strings.ContainsAny(s, "0123456789") {
			segs[i] = ":id"
		}
	}
	path = strings.TrimPrefix("/"+strings.Join(segs, "/"), "/")
	if path == "" {
		return "?", "rest"
	}
	return path, "rest"
}

// Trim keeps the newest keep lines of log once it has more than keep, as tail -n does, through a
// temp file renamed over it. It is best effort: a line another call appends during the copy is
// lost, and the error of a log that cannot be read or written is the caller's to ignore. The
// caller draws the one-in-every chance and reads the keep and every variables.
func Trim(s iface.Store, log string, keep int) error {
	data, err := s.ReadFile(log)
	if err != nil {
		return err
	}
	if bytes.Count(data, []byte("\n")) <= keep {
		return nil
	}
	return s.WriteAtomic(log, tailLines(data, keep))
}

// tailLines is data's last n lines, as tail -n n gives them: a last line with no newline counts.
func tailLines(data []byte, n int) []byte {
	end := len(data)
	if end > 0 && data[end-1] == '\n' {
		end--
	}
	for i := end - 1; i >= 0; i-- {
		if data[i] == '\n' {
			n--
			if n == 0 {
				return data[i+1:]
			}
		}
	}
	return data
}
