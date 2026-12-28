package release

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/redscaresu/swarm-dev/internal/agentenv"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/merge"
)

// agentsListSeconds is HERDR_LIST_WAIT (bin/lib/merge.sh): how long the read of herdr's agent list
// may take.
const agentsListSeconds = 30

// agentsListWait is agentsListSeconds as a bound.
const agentsListWait = agentsListSeconds * time.Second

// The whys of AgentProjects' warning: herdr's list failed, it could not be read, or it names no agent
// in a swarm project.
var (
	agentsWhyFailed = fmt.Sprintf("herdr agent list failed or took over %ds", agentsListSeconds)
	agentsWhyUnread = "herdr's agent list could not be read"
	agentsWhyNone   = "herdr lists no agent in a swarm project"
)

// The two kinds of row the Python printed: an agent's project from its restore files, or its cwd.
const (
	agentsKindProject = "project"
	agentsKindCwd     = "cwd"
)

// The keys the Python read in herdr's list and in each agent.
const (
	agentsKeyResult  = "result"
	agentsKeyAgents  = "agents"
	agentsKeySession = "agent_session"
	agentsKeyValue   = "value"
	agentsKeyCwd     = "cwd"
)

// agentsMarker is what comes right before the project's literal in a restore wrapper.
const agentsMarker = "SWARM_PROJECT="

// agentsConfig is the file, under a folder, that makes the folder a swarm project.
const agentsConfig = "/.claude/swarm/config"

// agentsWrapperExt ends a restore wrapper's name: <session>.py.
const agentsWrapperExt = ".py"

// agentsDataExt ends the name of a restore's data file, which the binary's own restore reads in place
// of a wrapper: <session>.restore.
const agentsDataExt = ".restore"

// AgentsIn is what AgentProjects reads beside Deps' Store and ProjectDir.
type AgentsIn struct {
	// Herdr is where herdr's agent list is read.
	Herdr iface.AgentRunner
	// ResumeDir is RESUME_DIR (bin/lib/agents.sh), which holds each agent's restore data file,
	// <session>.restore, or its restore wrapper, <session>.py. bin/lib/agents.sh keeps its one copy, so
	// the caller hands it in.
	ResumeDir string
	// Find is the project an agent's cwd is in, as find_project finds it from there with the project
	// setting empty, and false for none: project.Find, which this package may not import.
	Find func(cwd string) (string, bool)
	// Stderr takes the warning line.
	Stderr io.Writer
}

// AgentProjects is agent_projects (bin/lib/merge.sh): each swarm project (one with a
// .claude/swarm/config) where herdr runs an agent, once each, in herdr's order. An agent's project is
// the SWARM_PROJECT its restore sets (agentsRestore), else in.Find of its cwd. With none, it writes a
// warning on in.Stderr saying why (herdr's list failed, could not be read, or names no agent in a
// swarm project) and gives d.ProjectDir alone.
//
// The rows come as the bash had them: the Python's stdout (agentsPrint), read a line at a time by
// `IFS=$'\t' read -r kind dir` (agentsFields), so a newline or a tab inside a path splits or trims it
// as it did there. A row whose kind is not project is a cwd.
func AgentProjects(d Deps, in AgentsIn) []string {
	rows, why := agentsRows(d.Store, in)
	var out []string
	for _, line := range strings.Split(rows, "\n") {
		kind, dir := agentsFields(line)
		p := dir
		if kind != agentsKindProject {
			var ok bool
			if p, ok = in.Find(dir); !ok {
				continue
			}
		}
		if d.Store.IsFile(p+agentsConfig) && !slices.Contains(out, p) {
			out = append(out, p)
		}
	}
	if len(out) > 0 {
		return out
	}
	if why == "" {
		why = agentsWhyNone
	}
	_, _ = fmt.Fprintf(in.Stderr, "warning: %s, so only %s counts as running agents\n", why, d.ProjectDir)
	return []string{d.ProjectDir}
}

// agentsRows is the text the bash's loop reads, with why set when herdr's list failed or the Python
// raised. A command substitution dropped each NUL byte and the trailing newlines of the Python's
// stdout, and the here-string ended it with one newline.
func agentsRows(store iface.Store, in AgentsIn) (rows, why string) {
	list, err := in.Herdr.Agents(agentsListWait)
	if err != nil {
		return "", agentsWhyFailed
	}
	rows, ok := agentsPrint(store, in.ResumeDir, bytes.ReplaceAll(list, []byte{0}, nil))
	if !ok {
		why = agentsWhyUnread
	}
	return strings.TrimRight(strings.ReplaceAll(rows, "\x00", ""), "\n"), why
}

// agentsFields is `IFS=$'\t' read -r kind dir` over one line: tabs are IFS whitespace, so the ones
// at either end go, a run of them splits the two fields, and dir keeps the rest of the line, inner
// tabs and all.
func agentsFields(line string) (kind, dir string) {
	kind, rest, _ := strings.Cut(strings.TrimLeft(line, "\t"), "\t")
	return kind, strings.Trim(rest, "\t")
}

// agentsPrint is what the Python printed for list, herdr's agent list: a row for each agent in turn,
// "project\t<SWARM_PROJECT>" when its restore sets one, else "cwd\t<cwd>" when it has a cwd.
// ok is false where the Python raised: list is not UTF-8, is not JSON, or has no result.agents to
// walk; or an agent's row raised (agentsRow). The rows printed before that are kept, and no later
// agent is read.
func agentsPrint(store iface.Store, resumeDir string, list []byte) (rows string, ok bool) {
	if !utf8.Valid(list) {
		return "", false
	}
	agents, ok := agentsList(string(list))
	if !ok {
		return "", false
	}
	var b strings.Builder
	for _, a := range agents {
		row, ok := agentsRow(store, resumeDir, a)
		if !ok {
			return b.String(), false
		}
		b.WriteString(row)
	}
	return b.String(), true
}

// agentsList is json.load(...)["result"]["agents"] walked by a for loop. ok is false where Python
// raised: text is not JSON, a key is missing or its parent is no object, or agents cannot be walked
// (null, a number, a bool) or gives an item that is no agent (a non-empty object or string, whose
// keys or characters have no .get).
func agentsList(text string) (agents []any, ok bool) {
	v, err := merge.Loads(text)
	if err != nil {
		return nil, false
	}
	for _, key := range []string{agentsKeyResult, agentsKeyAgents} {
		o, isObject := v.(*merge.Object)
		if !isObject {
			return nil, false
		}
		if v, ok = o.Get(key); !ok {
			return nil, false
		}
	}
	switch v := v.(type) {
	case []any:
		return v, true
	case string, *merge.Object:
		return nil, !agentsTruthy(v)
	}
	return nil, false
}

// agentsRow is the Python's row for agent a, "" for none. ok is false where it raised: a is no
// object; its agent_session is truthy and no object; its restore data file or wrapper is read and does
// not decode (agentsRestore); or, with no project from either, its cwd is truthy and no string, or
// holds a lone surrogate, which print cannot encode.
func agentsRow(store iface.Store, resumeDir string, a any) (string, bool) {
	o, isObject := a.(*merge.Object)
	if !isObject {
		return "", false
	}
	session, ok := agentsSession(o)
	if !ok {
		return "", false
	}
	project, found, ok := agentsRestore(store, resumeDir, session)
	if !ok {
		return "", false
	}
	if found {
		return agentsKindProject + "\t" + project + "\n", true
	}
	cwd, _ := o.Get(agentsKeyCwd)
	if !agentsTruthy(cwd) {
		return "", true
	}
	s, isString := cwd.(string)
	if !isString || !utf8.ValidString(s) {
		return "", false
	}
	return agentsKindCwd + "\t" + s + "\n", true
}

// agentsSession is str((a.get("agent_session") or {}).get("value") or ""). ok is false where it
// raised: an agent_session that is truthy and no object.
func agentsSession(o *merge.Object) (string, bool) {
	s, _ := o.Get(agentsKeySession)
	if !agentsTruthy(s) {
		return "", true
	}
	so, isObject := s.(*merge.Object)
	if !isObject {
		return "", false
	}
	v, _ := so.Get(agentsKeyValue)
	if !agentsTruthy(v) {
		return "", true
	}
	return merge.Str(v), true
}

// agentsTruthy is Python's bool(v) for a value json.loads gives.
func agentsTruthy(v any) bool {
	switch v := v.(type) {
	case nil:
		return false
	case bool:
		return v
	case merge.Int:
		return v != "0"
	case float64:
		return v != 0
	case string:
		return v != ""
	case []any:
		return len(v) > 0
	case *merge.Object:
		return merge.Repr(v) != "{}"
	}
	return true
}

// agentsRestore is the project session's restore sets, from <resumeDir>/<session>.restore when that
// file exists, else from the wrapper beside it (agentsWrapper). A session id that is not word characters
// and - (agentsSessionID) names neither, and a data file that cannot be read finds none, as a wrapper
// that cannot be read does. ok is false for a data file that does not decode, as for a wrapper's bad
// literal.
func agentsRestore(store iface.Store, resumeDir, session string) (project string, found, ok bool) {
	if !agentsSessionID(session) {
		return "", false, true
	}
	b, err := store.ReadFile(agentsJoin(resumeDir, session+agentsDataExt))
	if errors.Is(err, fs.ErrNotExist) {
		return agentsWrapper(store, resumeDir, session)
	}
	if err != nil {
		return "", false, true
	}
	data, err := agentenv.DecodeRestore(b)
	return data.Project, true, err == nil
}

// agentsWrapper is the project session's restore wrapper sets: found is true when
// <resumeDir>/<session>.py can be read and its text has SWARM_PROJECT= then one quoted literal
// (agentsSearch). A read that fails, as an OSError did, finds none. ok is false where the Python
// raised: the file is not UTF-8, or the literal does not decode (agentsLiteral).
func agentsWrapper(store iface.Store, resumeDir, session string) (project string, found, ok bool) {
	b, err := store.ReadFile(agentsJoin(resumeDir, session+agentsWrapperExt))
	if err != nil {
		return "", false, true
	}
	if !utf8.Valid(b) {
		return "", false, false
	}
	// open() reads in universal newlines mode: \r\n and a lone \r each read as \n.
	text := strings.ReplaceAll(strings.ReplaceAll(string(b), "\r\n", "\n"), "\r", "\n")
	lit, found := agentsSearch(text)
	if !found {
		return "", false, true
	}
	project, ok = agentsLiteral(lit)
	return project, true, ok
}

// agentsSessionID is re.fullmatch(r"[\w-]+", s) on a str: one or more characters, each _, -, or a
// letter or number as str.isalnum counts them.
func agentsSessionID(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r != '_' && r != '-' && !unicode.IsLetter(r) && !unicode.IsNumber(r) {
			return false
		}
	}
	return true
}

// agentsJoin is os.path.join(dir, name) for a name that is not absolute.
func agentsJoin(dir, name string) string {
	if dir == "" || strings.HasSuffix(dir, "/") {
		return dir + name
	}
	return dir + "/" + name
}

// agentsSearch is the Python's re.search for SWARM_PROJECT= then the group
// ('(?:[^'\\]|\\.)*'|"(?:[^"\\]|\\.)*") over text: the first SWARM_PROJECT= that a whole quoted
// literal follows, and that literal with its quotes.
func agentsSearch(text string) (string, bool) {
	for at := 0; ; at++ {
		i := strings.Index(text[at:], agentsMarker)
		if i < 0 {
			return "", false
		}
		at += i
		if lit, ok := agentsQuoted(text[at+len(agentsMarker):]); ok {
			return lit, true
		}
	}
}

// agentsQuoted is the group at s's start: a ' or a ", then characters that are neither that quote
// nor a backslash, or a backslash and any one character but a newline (the . of \\.), up to the same
// quote. The match cannot backtrack to another end, as a backslash is only ever the start of an
// escape.
func agentsQuoted(s string) (string, bool) {
	if s == "" || s[0] != '\'' && s[0] != '"' {
		return "", false
	}
	for i := 1; i < len(s); i++ {
		switch s[i] {
		case s[0]:
			return s[:i+1], true
		case '\\':
			if i+1 == len(s) || s[i+1] == '\n' {
				return "", false
			}
			_, n := utf8.DecodeRuneInString(s[i+1:])
			i += n
		}
	}
	return "", false
}

// agentsSimple are the escapes ast.literal_eval reads as one character, the line continuation
// (a backslash then a newline) as none.
var agentsSimple = map[rune]string{
	'\n': "", '\\': `\`, '\'': `'`, '"': `"`,
	'a': "\a", 'b': "\b", 'f': "\f", 'n': "\n", 'r': "\r", 't': "\t", 'v': "\v",
}

// agentsHexLen is how many hex digits each hex escape takes, exactly.
var agentsHexLen = map[rune]int{'x': 2, 'u': 4, 'U': 8}

// agentsLiteral is ast.literal_eval(lit) for one quoted literal as agentsQuoted gives it, then print's
// encode of it. ok is false where either raised: a NUL byte or a newline in it (a NUL is refused in
// source, and a newline ends the literal short); a hex escape cut short or past U+10FFFF; any \N,
// as no Unicode name table is held (the epic's contradiction: repr never writes \N{...}); or a \u or
// \U surrogate, which print cannot encode. An octal escape takes one to three digits, and any other
// backslash is kept with the character after it.
func agentsLiteral(lit string) (string, bool) {
	body := lit[1 : len(lit)-1]
	if strings.IndexByte(body, 0) >= 0 {
		return "", false
	}
	var b strings.Builder
	for i := 0; i < len(body); {
		c := body[i]
		if c == '\n' {
			return "", false
		}
		if c != '\\' {
			b.WriteByte(c)
			i++
			continue
		}
		if i++; i == len(body) {
			return "", false
		}
		n, ok := agentsEscape(&b, body[i:])
		if !ok {
			return "", false
		}
		i += n
	}
	return b.String(), true
}

// agentsEscape writes what the escape at the start of s (the text after a backslash) gives, and
// returns how many bytes of s it took.
func agentsEscape(b *strings.Builder, s string) (int, bool) {
	r, n := utf8.DecodeRuneInString(s)
	if out, ok := agentsSimple[r]; ok {
		b.WriteString(out)
		return n, true
	}
	if r >= '0' && r <= '7' {
		end := 1
		for end < 3 && end < len(s) && s[end] >= '0' && s[end] <= '7' {
			end++
		}
		v, _ := strconv.ParseUint(s[:end], 8, 32)
		b.WriteRune(rune(v))
		return end, true
	}
	if digits, ok := agentsHexLen[r]; ok {
		if len(s) <= digits {
			return 0, false
		}
		v, err := strconv.ParseUint(s[1:1+digits], 16, 32)
		if err != nil || v > unicode.MaxRune || v >= 0xD800 && v <= 0xDFFF {
			return 0, false
		}
		b.WriteRune(rune(v))
		return 1 + digits, true
	}
	if r == 'N' {
		return 0, false
	}
	b.WriteByte('\\')
	b.WriteString(s[:n])
	return n, true
}
