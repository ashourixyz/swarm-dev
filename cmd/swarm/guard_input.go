package main

import (
	"errors"
	"unicode/utf8"

	"github.com/redscaresu/swarm-dev/internal/guard"
	"github.com/redscaresu/swarm-dev/internal/pyjson"
)

// The classes of the exceptions json.load(sys.stdin) raises on the hook's call, as the hook's
// `merge-guard: the check failed (<class>), so a call that says merge is refused` line names them.
const (
	guardInputNotUTF8 = "UnicodeDecodeError" // sys.stdin's strict UTF-8 read
	guardInputNotJSON = "JSONDecodeError"    // json.loads
	guardInputTooDeep = "RecursionError"     // json.loads nested past the recursion limit
)

// guardInput is the hook's call, data as it comes on stdin, read as json.load(sys.stdin) reads it in
// a UTF-8 session, for guard.ReadCall: bytes that are not UTF-8 are UnicodeDecodeError, and the decode
// is pyjson's, the module's one copy of json.loads, whose failure is JSONDecodeError, or RecursionError
// past its depth. Each object comes back a map[string]any holding a repeated key's last value, as
// pyjson's Get gives it, in lists too; every other value is as pyjson.Decode gives it.
//
// It reads three things otherwise than the Python, each a call Claude Code does not send. A Python in
// a C or POSIX locale reads bytes that are not UTF-8 with surrogateescape and goes on. Its RecursionError
// comes far sooner than pyjson's depth, where it runs out of frames. And an int of more digits than
// pyjson takes is JSONDecodeError here, where a Python with that limit (3.11, and 3.9.14 and 3.10.7
// on) raises ValueError and an older one reads it.
func guardInput(data []byte) (any, error) {
	if !utf8.Valid(data) {
		return nil, &guard.CallError{Class: guardInputNotUTF8, Detail: "the call is not UTF-8"}
	}
	v, err := pyjson.Decode(data)
	if errors.Is(err, pyjson.ErrTooDeep) {
		return nil, &guard.CallError{Class: guardInputTooDeep, Detail: err.Error()}
	}
	if err != nil {
		return nil, &guard.CallError{Class: guardInputNotJSON, Detail: err.Error()}
	}
	return guardInputValue(v), nil
}

// guardInputValue is v with each pyjson.Object in it made a map[string]any.
func guardInputValue(v any) any {
	switch v := v.(type) {
	case pyjson.Object:
		m := make(map[string]any, len(v))
		for _, member := range v {
			m[member.Key] = guardInputValue(member.Value)
		}
		return m
	case []any:
		list := make([]any, len(v))
		for i, x := range v {
			list[i] = guardInputValue(x)
		}
		return list
	}
	return v
}
