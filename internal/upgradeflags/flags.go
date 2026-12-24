// Package upgradeflags holds two rules swarm.sh upgrade restarts an agent by, moved to Go from bash's
// claude_flags and upgrade_path (bin/lib/lifecycle.sh): Flags, the folder and arguments of a pane's
// claude, read from herdr pane process-info, and Path, the PATH a restarted agent runs under. Nothing
// runs them yet: the port-upgrade epic's upgradeone takes both through its Deps, and the
// _upgrade-path entry runs Path.
package upgradeflags

import (
	"strings"
	"unicode/utf8"

	"github.com/redscaresu/swarm-dev/internal/panes"
	"github.com/redscaresu/swarm-dev/internal/pyjson"
)

// Outcome is what Flags found, each kept apart as claude_flags' exit codes keep them.
type Outcome int

const (
	// Found is a claude in the pane, with its folder and arguments (exit 0).
	Found Outcome = iota
	// NoClaude is a pane with no claude in it (exit 1). A process list Python's loop raises on
	// (an entry or argv of the wrong type) ends the same way, as its traceback exits 1.
	NoClaude
	// Control is a claude whose folder or an argument holds a control character, which a line
	// cannot carry and herdr refuses anyway (exit 3).
	Control
	// Unreadable is process-info that is not JSON or has no result.process_info object (exit 4).
	Unreadable
)

// NoFolder is the folder Flags gives a claude whose process has no cwd.
const NoFolder = "its folder"

// cliSuffix ends the path of an npm install's claude, run as node's argv[1].
const cliSuffix = "/@anthropic-ai/claude-code/cli.js"

// claudeName is the program name a claude runs under.
const claudeName = "claude"

// The arguments Flags drops with the value after each: the session the restart replaces.
var dropped = map[string]bool{"--session-id": true, "--resume": true}

// Flags reads herdr pane process-info's JSON (info) as claude_flags does: the first foreground
// process that is a claude (argv[0] named claude, or argv[1] a claude link or a path ending
// cliSuffix, as node runs an npm install's) gives its folder (NoFolder when it has no cwd) and its
// arguments, less --session-id and --resume with their values. Dir and args are set only on Found.
func Flags(info []byte) (dir string, args []string, out Outcome) {
	procs, ok := foreground(info)
	if !ok {
		return "", nil, Unreadable
	}
	for _, p := range procs {
		o, isObj := p.(pyjson.Object)
		if !isObj {
			return "", nil, NoClaude // p.get raises
		}
		rest, match, ok := claudeArgs(o)
		if !ok {
			return "", nil, NoClaude
		}
		if match {
			return kept(o, rest)
		}
	}
	return "", nil, NoClaude
}

// foreground is json.load(info)["result"]["process_info"].get("foreground_processes") or [], false
// where that raises one of the errors claude_flags catches. A truthy value that is no list gives
// nil: Python's loop over it raises, or its .get does, past the catch, and exits 1.
func foreground(info []byte) ([]any, bool) {
	d, err := pyjson.Decode(info)
	if err != nil {
		return nil, false
	}
	pi, ok := index(d, "result")
	if ok {
		pi, ok = index(pi, "process_info")
	}
	o, isObj := pi.(pyjson.Object)
	if !ok || !isObj {
		return nil, false // KeyError, TypeError or AttributeError
	}
	v, _ := o.Get("foreground_processes")
	if l, isList := v.([]any); isList || !panes.Truthy(v) {
		return l, true
	}
	return nil, true
}

// index is v[key], false where Python raises KeyError or TypeError.
func index(v any, key string) (any, bool) {
	o, ok := v.(pyjson.Object)
	if !ok {
		return nil, false
	}
	return o.Get(key)
}

// claudeArgs is the arguments after the claude in process p's argv, and whether p runs one; ok is
// false where Python raises (an argv that is no list or string, or a non-string name it reads).
func claudeArgs(p pyjson.Object) (rest []any, match, ok bool) {
	v, _ := p.Get("argv")
	if !panes.Truthy(v) {
		return nil, false, true
	}
	if _, isStr := v.(string); isStr {
		return nil, false, true // a string's characters name no claude
	}
	a, isList := v.([]any)
	if !isList {
		return nil, false, false // a[0] raises
	}
	a0, isStr := a[0].(string)
	if !isStr {
		return nil, false, false
	}
	if base(a0) == claudeName {
		return a[1:], true, true
	}
	if len(a) < 2 {
		return nil, false, true
	}
	a1, isStr := a[1].(string)
	if !isStr {
		return nil, false, false
	}
	if base(a1) == claudeName || strings.HasSuffix(a1, cliSuffix) {
		return a[2:], true, true
	}
	return nil, false, true
}

// base is os.path.basename(p): what follows its last slash, empty when it ends in one.
func base(p string) string { return p[strings.LastIndex(p, "/")+1:] }

// kept is claude_flags' answer for a claude with arguments rest: its folder, then rest less each
// dropped flag and the value after it, checked for control characters as Python checks them.
func kept(p pyjson.Object, rest []any) (string, []string, Outcome) {
	cwd, _ := p.Get("cwd")
	if !panes.Truthy(cwd) {
		cwd = NoFolder
	}
	out, skip := []any{cwd}, false
	for _, x := range rest {
		s, _ := x.(string)
		switch {
		case skip:
			skip = false
		case dropped[s]:
			skip = true
		default:
			out = append(out, x)
		}
	}
	for _, x := range out {
		bad, ok := control(x)
		if !ok {
			return "", nil, NoClaude
		}
		if bad {
			return "", nil, Control
		}
	}
	lines := make([]string, len(out))
	for i, x := range out {
		s, isStr := x.(string)
		if !isStr || !utf8.ValidString(s) {
			return "", nil, NoClaude // join raises on a non-string, print on a lone surrogate
		}
		lines[i] = s
	}
	return lines[0], lines[1:], Found
}

// control is Python's any(c < " " or c == "\x7f" for c in x), with ok false where that raises
// TypeError first: x is no str, list or dict, or a list item it reaches is no str. Over a list or
// dict each c is a whole string, which is < " " when empty or its first character is.
func control(x any) (bad, ok bool) {
	switch v := x.(type) {
	case string:
		return strings.IndexFunc(v, func(r rune) bool { return r < ' ' || r == 0x7f }) >= 0, true
	case []any:
		for _, e := range v {
			s, isStr := e.(string)
			if !isStr {
				return false, false
			}
			if controlItem(s) {
				return true, true
			}
		}
		return false, true
	case pyjson.Object:
		for _, m := range v {
			if controlItem(m.Key) {
				return true, true
			}
		}
		return false, true
	}
	return false, false
}

// controlItem is c < " " or c == "\x7f" for a whole string c.
func controlItem(c string) bool { return c < " " || c == "\x7f" }
