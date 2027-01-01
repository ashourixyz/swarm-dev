// Package hookinput reads a Claude Code hook's JSON input as the plugin's three hooks read it with
// python3: hooks/lead-stop.sh, hooks/agent-state.sh and hooks/user-caught-reminder.sh. Each runs
// `input="$(cat)"`, pipes it to a python3 snippet that json.loads it and prints one field a line,
// and takes those lines back through a command substitution. Fields gives what those lines hold
// once the shell has them. Each caller then reads them its own way: lead-stop and agent-state with
// `read -r` (ShellRead), the reminder as the command substitution left it.
//
// Fields reads as python3 does where its stdin and stdout are strict UTF-8: a UTF-8 locale such as
// en_GB.UTF-8, macOS's default. Under C, POSIX or C.UTF-8, or in python3's UTF-8 mode, python3's
// stdin and stdout use surrogateescape instead. Fields has no locale, so it does not follow that
// mode, and the two readings differ on two kinds of input. A byte that is not UTF-8 empties every
// field here, where surrogateescape keeps the fields beside it. A string holding a JSON escape from
// \udc80 to \udcff fails here, where surrogateescape prints it as the byte it stands for.
package hookinput

import (
	"bytes"
	"errors"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/redscaresu/swarm-dev/internal/pyjson"
)

// The keys whose string values Values holds.
const (
	KeyCwd           = "cwd"
	KeySessionID     = "session_id"
	KeyHookEventName = "hook_event_name"
	KeySource        = "source"
	KeyReason        = "reason"
	KeyPromptID      = "prompt_id" // no bash hook read it
)

// keyStopHookActive is the key lead-stop reads as a flag.
const keyStopHookActive = "stop_hook_active"

// stringKeys are the keys whose string values Values holds, in its order.
var stringKeys = []string{KeyCwd, KeySessionID, KeyHookEventName, KeySource, KeyReason, KeyPromptID}

// Values is what the hooks' python3 prints from one input, as the shell holds it, and two fields no bash
// hook read: PromptID and Keys.
type Values struct {
	// StopHookActive is set only when stop_hook_active is JSON true: not 1, not "true".
	StopHookActive bool
	// Each is the top-level key's value when it is a string with no LF, with its NUL bytes
	// dropped, as bash's command substitution drops them; else empty.
	Cwd, SessionID, HookEventName, Source, Reason, PromptID string
	// Keys are the names of the input's top-level keys, sorted, each once and as the JSON gives it.
	Keys []string
	// tooDeep is input nested past pyjson's limit. python3 raises RecursionError somewhere past
	// its own limit, which depends on its version (about 1000 for 3.9; 3.14 measures its stack),
	// and no snippet catches it, so each snippet exits 1.
	tooDeep bool
	// unprintable are the string keys whose value holds a lone surrogate (a JSON \ud800 with no
	// pair). python3's print raises UnicodeEncodeError on it, so a snippet that prints the key
	// exits 1. Such a key's value above is empty.
	unprintable []string
}

// Fields returns what the hooks' python3 prints from input, the hook's stdin. Input that is not
// JSON as json.load reads it, bytes that are not UTF-8 among it, or JSON that is not an object
// gives every field empty. Before the decode it drops NUL bytes and trailing LFs, as the hooks'
// `input="$(cat)"` does.
func Fields(input []byte) Values {
	input = bytes.TrimRight(bytes.ReplaceAll(input, []byte{0}, nil), "\n")
	v, err := pyjson.Decode(input)
	if errors.Is(err, pyjson.ErrTooDeep) {
		return Values{tooDeep: true}
	}
	obj, ok := v.(pyjson.Object)
	if err != nil || !ok {
		return Values{}
	}
	var out Values
	active, _ := obj.Get(keyStopHookActive)
	out.StopHookActive = active == true
	slots := []*string{&out.Cwd, &out.SessionID, &out.HookEventName, &out.Source, &out.Reason, &out.PromptID}
	for i, key := range stringKeys {
		raw, _ := obj.Get(key)
		s, isString := raw.(string)
		switch {
		case !isString || strings.Contains(s, "\n"):
		case !utf8.ValidString(s):
			out.unprintable = append(out.unprintable, key)
		default:
			*slots[i] = strings.ReplaceAll(s, "\x00", "")
		}
	}
	for _, m := range obj {
		out.Keys = append(out.Keys, m.Key)
	}
	slices.Sort(out.Keys)
	return out
}

// Fails reports whether the python3 snippet that prints keys exits 1 on this input: the input
// nests too deep, or one of the keys holds a value python3 cannot print. lead-stop's snippet
// prints KeyCwd (and the flag, which always prints), agent-state's the other four, the reminder's
// KeyCwd. lead-stop and agent-state then exit 0; the reminder takes cwd as empty.
func (v Values) Fails(keys ...string) bool {
	if v.tooDeep {
		return true
	}
	for _, key := range keys {
		if slices.Contains(v.unprintable, key) {
			return true
		}
	}
	return false
}

// ShellRead returns s as `read -r` leaves it under bash's default IFS: leading and trailing
// spaces and tabs gone, and nothing else, so CR, NBSP and every other kind of space stay. A line
// read never holds LF, and Fields gives none.
func ShellRead(s string) string {
	return strings.Trim(s, " \t")
}
