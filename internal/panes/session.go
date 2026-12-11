package panes

import (
	"errors"
	"strconv"
	"unicode/utf8"

	"github.com/redscaresu/swarm-dev/internal/merge"
	"github.com/redscaresu/swarm-dev/internal/pyjson"
)

// The keys SessionForPane reads in an agent of herdr's list, beside waitingPane.
const (
	sessionAgentKey = "agent_session"
	sessionValueKey = "value"
)

// SessionForPane is session_for_pane's read of herdr's agent list, list as `herdr agent list` prints
// it: the agent_session.value of the first agent whose pane_id is pane, in Python's str() form, as
// bash's json expression gave it:
//
//	next(((a.get('agent_session') or {}).get('value','') for a in d['result']['agents'] if a.get('pane_id')=='<pane>'),'')
//
// A value that is a string is itself, a null one is "None", and any other is as Python's str() writes
// it. found is false, with no error, when no agent has that pane_id (a pane_id that is no string, such
// as a number, never matches), or its agent_session is falsy (missing, null, {}) or has no value.
//
// The error is for a list the expression raised on: one that is not JSON, or has no result.agents;
// agents that is no list (an empty object or string reads as no agents); an agent that is no object,
// before the match; an agent_session that is truthy and no object; and a string value that is not
// UTF-8 (a lone surrogate from a \u escape), which Python's print refused.
//
// pane is compared as given. bash pasted it into the Python program, so a quote or a backslash in it
// changed the program; herdr's pane ids hold neither.
func SessionForPane(list []byte, pane string) (id string, found bool, err error) {
	entries, err := waitingEntries(list)
	if err != nil {
		return "", false, err
	}
	for _, e := range entries {
		a, ok := e.(pyjson.Object)
		if !ok {
			return "", false, errors.New("herdr's agent list holds an agent that is no object")
		}
		if p, _ := a.Get(waitingPane); sessionPaneIs(p, pane) {
			return sessionValue(a)
		}
	}
	return "", false, nil
}

// sessionPaneIs is Python's a.get('pane_id') == pane: only a string pane_id can equal it.
func sessionPaneIs(p any, pane string) bool {
	s, ok := p.(string)
	return ok && s == pane
}

// sessionValue is the matched agent a's (a.get('agent_session') or {}).get('value') with an empty
// default, and whether it has one.
func sessionValue(a pyjson.Object) (string, bool, error) {
	s, _ := a.Get(sessionAgentKey)
	if !truthy(s) {
		return "", false, nil
	}
	o, ok := s.(pyjson.Object)
	if !ok {
		return "", false, errors.New("herdr's agent list holds an " + sessionAgentKey + " that is no object")
	}
	v, ok := o.Get(sessionValueKey)
	if !ok {
		return "", false, nil
	}
	if str, isString := v.(string); isString {
		if !utf8.ValidString(str) {
			return "", false, errors.New("the pane's session id is not UTF-8")
		}
		return str, true, nil
	}
	return merge.Str(sessionMergeValue(v)), true, nil
}

// sessionMergeValue is v in the types merge.Str writes: an int as a merge.Int and an object as a
// *merge.Object, its keys in order.
func sessionMergeValue(v any) any {
	switch v := v.(type) {
	case int64:
		return merge.Int(strconv.FormatInt(v, 10))
	case pyjson.BigInt:
		return merge.Int(v)
	case []any:
		out := make([]any, len(v))
		for i, x := range v {
			out[i] = sessionMergeValue(x)
		}
		return out
	case pyjson.Object:
		o := &merge.Object{}
		for _, m := range v {
			o.Set(m.Key, sessionMergeValue(m.Value))
		}
		return o
	}
	return v
}
