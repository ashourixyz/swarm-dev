package doctor

import (
	"encoding/json"
	"fmt"
	"strings"
)

// mergeForms are the forms of swarm.sh merge an agent runs before its PR URL, as merge_allowed
// (bin/lib/lifecycle.sh) lists them: --head and --board (a conductor), --release --head and the plain
// form (the lead). %s is a head SHA.
var mergeForms = []string{"--head %s ", "--board ", "--release --head %s ", ""}

// mergeSamples are the two SHAs and PR numbers each form is tried on, so a rule tied to one PR or SHA
// does not count.
var mergeSamples = []struct {
	sha string
	pr  int
}{{"0123abc", 1}, {"fedcba9", 98765}}

// MergeAllowed reports whether the permissions.allow lists of the settings files (their bytes, the
// user's first, then the project's shared and local ones), pooled, let through every form of
// swarm.sh merge an agent runs on PRs of origin's repo (o/r when origin is not on GitHub), as
// merge_allowed decides it. A rule is Bash(<command>), with * for any text and the older :* suffix;
// Bash alone, or a pattern of only *, does not count, since auto mode sets such broad rules aside. A
// file that is missing, not JSON or holds no list there adds no rule.
func MergeAllowed(settings [][]byte, origin string) bool {
	owner, repo, isGitHub := ownerRepo(mergeOrigin, origin)
	if !isGitHub {
		owner, repo = "o", "r"
	}
	prs := "https://github.com/" + owner + "/" + repo + "/pull/"
	var rules []string
	for _, data := range settings {
		rules = append(rules, allowRules(data)...)
	}
	for _, s := range mergeSamples {
		for _, form := range mergeForms {
			cmd := "swarm.sh merge " + strings.ReplaceAll(form, "%s", s.sha) + prs + fmt.Sprint(s.pr)
			if !anyAllows(rules, cmd) {
				return false
			}
		}
	}
	return true
}

// allowRules is the string rules of permissions.allow in one settings file's bytes.
func allowRules(data []byte) []string {
	var doc struct {
		Permissions struct {
			Allow []any `json:"allow"`
		} `json:"permissions"`
	}
	if json.Unmarshal(data, &doc) != nil {
		return nil
	}
	var rules []string
	for _, r := range doc.Permissions.Allow {
		if s, isString := r.(string); isString {
			rules = append(rules, s)
		}
	}
	return rules
}

func anyAllows(rules []string, cmd string) bool {
	for _, r := range rules {
		if allows(r, cmd) {
			return true
		}
	}
	return false
}

// allows reports whether rule, a Bash(<pattern>) rule, matches all of cmd.
func allows(rule, cmd string) bool {
	pat, isBash := strings.CutPrefix(rule, "Bash(")
	if !isBash || !strings.HasSuffix(pat, ")") {
		return false
	}
	pat = strings.TrimSuffix(pat, ")")
	if p, old := strings.CutSuffix(pat, ":*"); old {
		pat = p + "*"
	}
	if strings.Trim(pat, "*") == "" {
		return false
	}
	return globMatch(pat, cmd)
}

// globMatch reports whether pat, where * stands for any text and every other byte for itself, matches
// all of s.
func globMatch(pat, s string) bool {
	parts := strings.Split(pat, "*")
	if len(parts) == 1 {
		return pat == s
	}
	first, last := parts[0], parts[len(parts)-1]
	if len(s) < len(first)+len(last) || !strings.HasPrefix(s, first) || !strings.HasSuffix(s, last) {
		return false
	}
	rest := s[len(first) : len(s)-len(last)]
	for _, p := range parts[1 : len(parts)-1] {
		i := strings.Index(rest, p)
		if i < 0 {
			return false
		}
		rest = rest[i+len(p):]
	}
	return true
}
