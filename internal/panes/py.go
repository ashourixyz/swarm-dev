package panes

import "github.com/redscaresu/swarm-dev/internal/merge"

// This file exports the Python reads the rules here share with internal/agentnames' list_field.

// Agents is d['result']['agents'] of herdr's agent list as read (list), as a Python loop over it sees
// it. The error is for a list that is not JSON or has no result.agents, and for agents that is a
// non-empty object or string, whose loop gives keys or characters with no .get.
func Agents(list []byte) ([]any, error) { return waitingEntries(list) }

// Truthy is Python's bool(v) for v as pyjson.Decode gives it.
func Truthy(v any) bool { return truthy(v) }

// Str is Python's str(v) for v as pyjson.Decode gives it: a string is itself, None is "None", and any
// other value is as print() writes it.
func Str(v any) string { return merge.Str(sessionMergeValue(v)) }
