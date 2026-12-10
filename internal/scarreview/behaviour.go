package scarreview

import (
	"slices"
	"strconv"
	"strings"
)

// This file matches a note to the docs by behaviour: the swarm.sh commands, their flags and the
// setting keys a note quotes, against the docs lines that changed since the version the lead moved
// from. Most notes cite no PR, so a PR-number match alone misses them. A match is a check verdict,
// never covered: the lead reads the lines and makes the call.

// term is one command, flag or setting key a note quotes.
type term struct {
	show string // as the report names it: swarm.sh finish, swarm.sh merge --release, queue_minutes
	cmd  string // the command, lower-cased: finish, or /swarm-dev:swarm; "" for a setting key
	flag string // the flag, such as --release; "" for none
	key  string // the setting key, lower-cased; "" for a command
}

// The words around a command in a note.
const (
	swarmSh     = "swarm.sh "
	slashPrefix = "/swarm-dev:"
	flagPrefix  = "--"
)

// quoted gives the terms text quotes: each swarm.sh command and flag of one, each swarm-dev slash
// command, and each setting key with an underscore. Flags come first, as the most exact, then
// commands, then keys; each group sorted and each term once.
func quoted(text string, w Words) []term {
	low := strings.ToLower(text)
	var flags, cmds, keys []term
	for _, m := range commandRef.FindAllStringIndex(low, -1) {
		name := low[m[0]:m[1]]
		cmd := strings.TrimPrefix(name, swarmSh)
		cmds = append(cmds, term{show: name, cmd: cmd})
		if !strings.HasPrefix(name, swarmSh) {
			continue
		}
		for _, f := range flagsAfter(low[m[1]:]) {
			flags = append(flags, term{show: name + " " + f, cmd: cmd, flag: f})
		}
	}
	for _, k := range w.settingKeys() {
		k = strings.ToLower(k)
		if hasWord(low, k) {
			keys = append(keys, term{show: k, key: k})
		}
	}
	byShow := func(a, b term) int { return strings.Compare(a.show, b.show) }
	same := func(a, b term) bool { return a.show == b.show }
	var out []term
	for _, g := range [][]term{flags, cmds, keys} {
		slices.SortFunc(g, byShow)
		out = append(out, slices.CompactFunc(g, same)...)
	}
	return out
}

// commandEnd ends the words a command's flags are read from: a code span's close, a new line, or a
// shell operator.
const commandEnd = "`\n;|&)"

// flagsAfter gives the flags in rest, the text right after a swarm.sh command, up to commandEnd.
func flagsAfter(rest string) []string {
	if i := strings.IndexAny(rest, commandEnd); i >= 0 {
		rest = rest[:i]
	}
	var out []string
	for _, f := range strings.Fields(rest) {
		if f = flagWord(f); f != "" {
			out = append(out, f)
		}
	}
	return out
}

// flagWord is token as a flag, its value and the punctuation around it dropped (--since=x. gives
// --since), or "" when it is no flag.
func flagWord(token string) string {
	token = strings.Trim(token, "`'\"([.,:")
	token, _, _ = strings.Cut(token, "=")
	token = strings.TrimRight(token, "]")
	if len(token) <= len(flagPrefix) || !strings.HasPrefix(token, flagPrefix) || !isWordByte(token[len(flagPrefix)]) {
		return ""
	}
	return token
}

// isWordByte reports whether b may be part of a command, flag or key: a-z, 0-9, _ or -.
func isWordByte(b byte) bool {
	return b >= 'a' && b <= 'z' || b >= '0' && b <= '9' || b == '_' || b == '-'
}

// hasWord reports whether s, lower-cased, holds word with no word byte on either side of it, so
// finish never matches review-finished or finish-<slug>.
func hasWord(s, word string) bool {
	for i := 0; word != ""; {
		j := strings.Index(s[i:], word)
		if j < 0 {
			return false
		}
		start, end := i+j, i+j+len(word)
		if (start == 0 || !isWordByte(s[start-1])) && (end == len(s) || !isWordByte(s[end])) {
			return true
		}
		i = start + 1
	}
	return false
}

// names reports whether line, a docs line lower-cased, names t. A command is named as swarm.sh
// <cmd>, or as a code span whose first word is the command (`finish`, `finish <slug>`); a slash
// command by its full name or as a code span `/<name>`. A flag is named when its command is and the
// line holds the flag too. A setting key is named as a word.
func (t term) names(line string) bool {
	if t.key != "" {
		return hasWord(line, t.key)
	}
	if !namesCommand(line, t.cmd) {
		return false
	}
	if t.flag == "" {
		return true
	}
	for _, f := range strings.Fields(line) {
		if flagWord(f) == t.flag {
			return true
		}
	}
	return false
}

// namesCommand is names for a command alone.
func namesCommand(line, cmd string) bool {
	short, slash := strings.CutPrefix(cmd, slashPrefix)
	if slash {
		if hasWord(line, cmd) {
			return true
		}
		short = "/" + short
	} else if hasWord(line, swarmSh+cmd) {
		return true
	}
	spans := strings.Split(line, "`")
	for i := 1; i < len(spans); i += 2 {
		if f := strings.Fields(spans[i]); len(f) > 0 && f[0] == short {
			return true
		}
	}
	return false
}

// NewDocLines gives a Change, New set, for each line of the doc named name that the same doc of the
// older version (old; nil when that version had no such doc) does not hold: a line is new when no
// line of old is the same once both are trimmed. Blank lines are left out.
func NewDocLines(name string, data, old []byte) []Change {
	had := map[string]bool{}
	for _, l := range splitLines(strings.ToValidUTF8(string(old), "�")) {
		had[strings.TrimSpace(l)] = true
	}
	var out []Change
	for i, l := range splitLines(strings.ToValidUTF8(string(data), "�")) {
		t := strings.TrimSpace(l)
		if t != "" && !had[t] {
			out = append(out, Change{Where: name + ":" + strconv.Itoa(i+1), Line: t, New: true})
		}
	}
	return out
}

// namedTerm is the first term of terms that line names, and true.
func namedTerm(terms []term, line string) (string, bool) {
	low := strings.ToLower(line)
	for _, t := range terms {
		if t.names(low) {
			return t.show, true
		}
	}
	return "", false
}

// sharedNums is each PR or issue number on repo that two or more items name. A doc line that names
// one is no match on its own: two notes that cite one PR say nothing about whether a doc covers
// either.
func sharedNums(items []Item, repo string) map[int]bool {
	seen := map[int]int{}
	for _, it := range items {
		mine := map[int]bool{}
		for _, r := range refsIn(it.Text, repo) {
			if !mine[r.num] {
				mine[r.num] = true
				seen[r.num]++
			}
		}
	}
	shared := map[int]bool{}
	for n, c := range seen {
		if c > 1 {
			shared[n] = true
		}
	}
	return shared
}

// without is refs less those whose number is in drop.
func without(refs []ref, drop map[int]bool) []ref {
	var out []ref
	for _, r := range refs {
		if !drop[r.num] {
			out = append(out, r)
		}
	}
	return out
}
