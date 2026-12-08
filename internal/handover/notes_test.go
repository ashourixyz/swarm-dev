package handover

import (
	"errors"
	"os"
	"slices"
	"strconv"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/merge"
)

// notesData holds each case's inputs and what handover.py's pr_lines, agent_lines, write_snapshot
// and write_restore gave on them, recorded once with python3 -I from bin/lib/handover.py; the PR
// that added it shows the run. An output that is {"raises": <exception>} is a traceback.
const notesData = "testdata/notes.json"

// field is o's key, failing the test when o is no object or lacks it.
func field(t *testing.T, o any, key string) any {
	t.Helper()
	obj, ok := o.(*merge.Object)
	if !ok {
		t.Fatalf("%s: %s is no object", notesData, merge.Repr(o))
	}
	v, ok := obj.Get(key)
	if !ok {
		t.Fatalf("%s: no %q in %s", notesData, key, merge.Repr(o))
	}
	return v
}

// strs is a JSON list of strings.
func strs(t *testing.T, v any) []string {
	t.Helper()
	var out []string
	for _, s := range v.([]any) {
		out = append(out, s.(string))
	}
	return out
}

// number is a JSON integer.
func number(t *testing.T, v any) int {
	t.Helper()
	n, err := strconv.Atoi(string(v.(merge.Int)))
	if err != nil {
		t.Fatal(err)
	}
	return n
}

// noteCase is one case's inputs, with the defaults the recorder gives a case that names no facts.
func noteCase(t *testing.T, c any) (Facts, Env, map[string]bool) {
	t.Helper()
	f := field(t, c, "facts")
	get := func(key string) any { return field(t, f, key) }
	facts := Facts{
		When: get("when").(string), Checkout: get("checkout").(string), Commit: get("commit").(string),
		Branch: get("branch").(string), Memory: get("memory").(string), BoardRepo: get("board_repo").(string),
		PatchSize: int64(number(t, get("patch_size"))), Logs: number(t, get("logs")),
	}
	for _, s := range get("skipped").([]any) {
		pair := strs(t, s)
		facts.Skipped = append(facts.Skipped, Skip{Path: pair[0], Why: pair[1]})
	}
	vars := field(t, c, "env").(*merge.Object)
	env := func(key string) (string, bool) {
		v, ok := vars.Get(key)
		s, _ := v.(string)
		return s, ok
	}
	own := map[string]bool{}
	if o, ok := c.(*merge.Object).Get("own"); ok {
		for _, p := range strs(t, o) {
			own[p] = true
		}
	}
	return facts, env, own
}

// check compares one output with what Python gave: equal, or an error where Python raised.
func check[T any](t *testing.T, what string, want any, got T, err error, same func(T, any) bool) {
	t.Helper()
	if o, ok := want.(*merge.Object); ok {
		if !errors.Is(err, ErrRaises) {
			t.Errorf("%s = %q, %v; Python raised %s", what, merge.Repr(got), err, merge.Str(field(t, o, "raises")))
		}
		return
	}
	if err != nil || !same(got, want) {
		t.Errorf("%s = %q, %v\nPython gave %q", what, merge.Repr(got), err, merge.Repr(want))
	}
}

// TestNotes pins PRLines, AgentLines, Snapshot and Restore to handover.py's output, byte for byte,
// on every recorded case. If the Go prints a field, a line or a branch other than the Python does,
// or passes a value the Python raises on, a case goes red.
func TestNotes(t *testing.T) {
	data, err := os.ReadFile(notesData)
	if err != nil {
		t.Fatal(err)
	}
	all, err := merge.Loads(string(data))
	if err != nil {
		t.Fatal(err)
	}
	lines := func(got []string, want any) bool { return slices.Equal(got, strs(t, want)) }
	text := func(got string, want any) bool { return got == want }
	for _, c := range field(t, all, "cases").([]any) {
		facts, env, own := noteCase(t, c)
		t.Run(field(t, c, "name").(string), func(t *testing.T) {
			prs, err := PRLines(env)
			check(t, "PRLines", field(t, c, "prs"), prs, err, lines)
			agents, err := AgentLines(env, own)
			check(t, "AgentLines", field(t, c, "agents"), agents, err, lines)
			snap, err := Snapshot(facts, env, own)
			check(t, "Snapshot", field(t, c, "snapshot"), snap, err, text)
			restore, err := Restore(facts, env)
			check(t, "Restore", field(t, c, "restore"), restore, err, text)
		})
	}
}
