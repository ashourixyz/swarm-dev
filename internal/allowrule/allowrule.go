// Package allowrule decides whether Claude Code's settings let an agent run swarm.sh merge, as
// merge_allowed's inline Python decided it before the port deleted it, and gives the line
// merge_rule_stop printed when they do not. cmd/swarm's _merge-rule entry calls it, and bash's
// merge_rule_stop, merge_allowed and claude_settings run that entry.
//
// It reads only the permissions.allow lists of the settings files, so a deny or ask rule, or managed
// settings, can still block a merge it passes. It prints no byte of any settings file (they can hold
// tokens under env) and writes no file.
package allowrule

import (
	"errors"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/pyjson"
)

// Rule is the permissions.allow rule that lets an agent run swarm.sh merge as the conductor's and
// the lead's briefs write it. Without one, Claude Code refuses an agent every merge (v0.28.0: the
// user merged 8 approved PRs by hand).
const Rule = "Bash(swarm.sh merge *)"

// The settings files' names: settings.json in the user's config dir and in the project's .claude/,
// and settings.local.json beside the project's.
const (
	settingsName = "settings.json"
	localName    = "settings.local.json"
	projectDir   = ".claude"
)

// mergeAgent is the merge setting under which a conductor merges its stories' PRs, so it needs Rule.
const mergeAgent = "agent"

// originBound is how long git remote get-url origin may run.
const originBound = 30 * time.Second

// A rule is Bash(<pattern>), with * for any text, newlines too. The older form ends the pattern :*,
// which counts as a *.
const (
	bashOpen     = "Bash("
	bashClose    = ")"
	legacySuffix = ":*"
	wildcard     = "*"
)

// githubOrigin finds the owner and the repo in a GitHub remote URL, https or ssh, with any .git and
// trailing / taken off the repo. It is the Python's pattern, and Go's regexp matches it the same way:
// the leftmost match, the shortest repo, and [^/] taking a newline too.
var githubOrigin = regexp.MustCompile(`github\.com[:/]+([^/]+)/([^/]+?)(?:\.git)?/*$`)

// noOrigin is the owner and repo the probed commands name when the origin is not a GitHub repo.
var noOrigin = [2]string{"o", "r"}

// shaMark is where a form takes the probe's head SHA.
const shaMark = "{sha}"

// forms are what an agent's swarm.sh merge passes before the PR URL: a conductor's --head <sha> and
// --board, the lead's --release --head <sha> and the plain form.
var forms = []string{"--head " + shaMark + " ", "--board ", "--release --head " + shaMark + " ", ""}

// probes are the two heads and PR numbers each form is tried on, so a rule tied to one PR or to one
// SHA does not count.
var probes = []struct {
	sha string
	pr  int
}{{"0123abc", 1}, {"fedcba9", 98765}}

// Reader reads the settings files through Store and the project's origin through Repo.
type Reader struct {
	Store iface.Store
	Repo  iface.Repo
	// ConfigDir is the user's Claude Code config dir: CLAUDE_CONFIG_DIR, or HOME/.claude. bash passes
	// it, since a rules package reads no environment.
	ConfigDir string
	// Project is the project's root, which holds .claude/ and whose origin names the PRs.
	Project string
}

// Files is claude_settings: the settings files that can hold Rule, the user's first, then the
// project's shared and local ones. Each path is joined as bash joined it, never cleaned.
func (r Reader) Files() []string {
	return []string{
		r.ConfigDir + "/" + settingsName,
		r.Project + "/" + projectDir + "/" + settingsName,
		r.Project + "/" + projectDir + "/" + localName,
	}
}

// Allowed is merge_allowed: whether the permissions.allow lists of Files, pooled, let through every
// form on both probes, against the project's GitHub origin (o/r with none). A rule that is Bash
// alone, or whose pattern is only *, does not count: agents run in auto mode, which sets such broad
// rules aside. A file that cannot be read, or is not JSON, counts as no rule. A file nested past
// pyjson's limit makes it false whatever the others hold, as the Python's uncaught RecursionError
// exited 1.
func (r Reader) Allowed() bool {
	cmds := commands(r.origin())
	var rules []string
	for _, f := range r.Files() {
		allow, err := r.allowList(f)
		if err != nil {
			return false
		}
		rules = append(rules, allow...)
	}
	for _, cmd := range cmds {
		if !anyAllows(rules, cmd) {
			return false
		}
	}
	return true
}

// Stop is merge_rule_stop: under merge = agent with Allowed false, the line that says why no
// conductor may start, and true. The line names each of Files, a project file by its path under
// Project, and Rule, so a rule Allowed misreads still says why rather than stopping conductors
// silently. With any other merge it reads no file and returns "", false.
func (r Reader) Stop(merge string) (string, bool) {
	if merge != mergeAgent || r.Allowed() {
		return "", false
	}
	shown := r.Files()
	for i, f := range shown {
		shown[i] = strings.TrimPrefix(f, r.Project+"/")
	}
	return "no conductor started: merge = agent and no allow rule for swarm.sh merge in " + strings.Join(shown, ", ") +
		"; add \"" + Rule + "\" to permissions.allow in one of them (swarm.sh init checks it)", true
}

// origin is the owner and repo of the project's origin, as git remote get-url origin prints it with
// its trailing newlines taken off, as bash's $(...) took them: noOrigin when git fails, runs past
// originBound, or prints no GitHub URL.
func (r Reader) origin() [2]string {
	got, err := r.Repo.Run(iface.GitCall{Dir: r.Project, Bound: originBound, Args: []string{"remote", "get-url", "origin"}})
	if err != nil || got.TimedOut || got.Code != 0 {
		return noOrigin
	}
	m := githubOrigin.FindStringSubmatch(strings.TrimRight(got.Stdout, "\n"))
	if m == nil {
		return noOrigin
	}
	return [2]string{m[1], m[2]}
}

// commands are the swarm.sh merge commands a rule must let through: each form on each probe, on a
// PR of the repo o names.
func commands(o [2]string) []string {
	prs := "https://github.com/" + o[0] + "/" + o[1] + "/pull/"
	var cmds []string
	for _, p := range probes {
		for _, f := range forms {
			cmds = append(cmds, "swarm.sh merge "+strings.ReplaceAll(f, shaMark, p.sha)+prs+strconv.Itoa(p.pr))
		}
	}
	return cmds
}

// allowList is the strings of path's permissions.allow list, as the Python read
// json.load(open(path, encoding="utf-8"))["permissions"]["allow"]. It is empty when the file cannot
// be read, is not UTF-8 or not JSON (pyjson.Decode refuses both, as json.load raised ValueError), its
// top or its permissions is not an object (TypeError), it has no permissions or no allow (KeyError),
// or allow is not a list. An item that is not a string is skipped, as the Python's isinstance check
// skipped it. The one error is pyjson.ErrTooDeep.
func (r Reader) allowList(path string) ([]string, error) {
	data, err := r.Store.ReadFile(path)
	if err != nil {
		return nil, nil
	}
	top, err := pyjson.Decode(data)
	if errors.Is(err, pyjson.ErrTooDeep) {
		return nil, err
	}
	if err != nil {
		return nil, nil
	}
	perms, _ := member(top, "permissions")
	allow, _ := member(perms, "allow")
	items, _ := allow.([]any)
	var rules []string
	for _, item := range items {
		if s, ok := item.(string); ok {
			rules = append(rules, s)
		}
	}
	return rules, nil
}

// member is key's value in v, when v is an object that has it.
func member(v any, key string) (any, bool) {
	obj, ok := v.(pyjson.Object)
	if !ok {
		return nil, false
	}
	return obj.Get(key)
}

// anyAllows reports whether one of rules lets cmd through.
func anyAllows(rules []string, cmd string) bool {
	for _, rule := range rules {
		if allows(rule, cmd) {
			return true
		}
	}
	return false
}

// allows reports whether rule, Bash(<pattern>), lets cmd through: the pattern, its :* suffix read as
// *, matches all of cmd. A pattern of only * (or none) never does.
func allows(rule, cmd string) bool {
	if !strings.HasPrefix(rule, bashOpen) || !strings.HasSuffix(rule, bashClose) {
		return false
	}
	pat := rule[len(bashOpen) : len(rule)-len(bashClose)]
	if p, ok := strings.CutSuffix(pat, legacySuffix); ok {
		pat = p + wildcard
	}
	if strings.Trim(pat, wildcard) == "" {
		return false
	}
	return globMatch(pat, cmd)
}

// globMatch reports whether all of s is pat with each * standing for any run of bytes, newlines
// too: the Python's re.fullmatch of the pieces between the *s, each escaped, joined by .* under
// re.S. Every other byte of pat stands for itself, so no pattern is compiled. The first piece must
// start s and the last end it, without overlapping, and each piece between must follow the one
// before; taking each at its first place leaves the most room for the rest.
func globMatch(pat, s string) bool {
	pieces := strings.Split(pat, wildcard)
	if len(pieces) == 1 {
		return s == pat
	}
	first, last := pieces[0], pieces[len(pieces)-1]
	if len(s) < len(first)+len(last) || !strings.HasPrefix(s, first) || !strings.HasSuffix(s, last) {
		return false
	}
	rest := s[len(first) : len(s)-len(last)]
	for _, p := range pieces[1 : len(pieces)-1] {
		i := strings.Index(rest, p)
		if i < 0 {
			return false
		}
		rest = rest[i+len(p):]
	}
	return true
}
