package sessions

import (
	"errors"
	"testing"
)

// If PromptHolds stops skipping a sidechain, an assistant entry, an automated prompt, an isMeta entry
// or a tool result, stops reading every line, stops joining a content list's text blocks, or stops
// reading whitespace as one space (Python's whitespace, U+001C and U+3000 included), a row goes red.
func TestPromptHolds(t *testing.T) {
	const line = "From the conductor:"
	for _, c := range []struct {
		name, log, line string
		want            bool
	}{
		{"a prompt holding the line", `{"type":"user","message":{"content":"From the conductor:\n\nfix it"}}`, line, true},
		{"its whitespace aside", `{"type":"user","message":{"content":"From  the\tconductor:"}}`, "From the\x1c conductor:　", true},
		{"a later line, after one that is no JSON", "not json\n{\"type\":\"user\",\"message\":{\"content\":\"From the conductor:\"}}", line, true},
		{"text blocks, joined by a space", `{"type":"user","message":{"content":[{"type":"text","text":"From the"},{"type":"image"},{"type":"text","text":"conductor:"}]}}`, line, true},
		{"content that is no string, read as str()", `{"type":"user","message":{"content":42}}`, "42", true},
		{"a sidechain prompt", `{"type":"user","isSidechain":true,"message":{"content":"From the conductor:"}}`, line, false},
		{"an assistant entry", `{"type":"assistant","message":{"content":"From the conductor:"}}`, line, false},
		{"a task notification", `{"type":"user","message":{"content":"<task-notification>From the conductor:"}}`, line, false},
		{"an isMeta entry", `{"type":"user","isMeta":true,"message":{"content":"From the conductor:"}}`, line, false},
		{"a tool result", `{"type":"user","message":{"content":[{"type":"tool_result","content":"From the conductor:"}]}}`, line, false},
		{"another prompt", `{"type":"user","message":{"content":"From the review agent:"}}`, line, false},
		{"an empty line asked for", `{"type":"user","message":{"content":"x"}}`, " \t", false},
		{"no log", "", line, false},
	} {
		got, err := PromptHolds([]byte(c.log), c.line)
		if err != nil || got != c.want {
			t.Errorf("%s: PromptHolds = %v, %v; want %v, nil", c.name, got, err, c.want)
		}
	}
}

// If PromptHolds stops failing on a user entry whose message is no object, as the Python raised and so
// failed, or fails on one that is a sidechain's (the Python never read it), a row goes red.
func TestPromptHoldsMessageNotObject(t *testing.T) {
	_, err := PromptHolds([]byte(`{"type":"user","message":"From the conductor:"}`), "From the conductor:")
	if !errors.Is(err, ErrMessageNotObject) {
		t.Errorf("a message that is no object: error %v, want ErrMessageNotObject", err)
	}
	got, err := PromptHolds([]byte(`{"type":"user","isSidechain":true,"message":"x"}`), "x")
	if err != nil || got {
		t.Errorf("a sidechain's message that is no object: %v, %v; want false, nil", got, err)
	}
}

// If Listed stops taking busy or waiting as taken, takes idle, gone or unknown as taken, or reads a
// session for an empty sid, a row goes red.
func TestListed(t *testing.T) {
	for _, c := range []struct {
		sid, listing string
		want         bool
	}{
		{"s1", `[{"sessionId":"s1","status":"busy"}]`, true},
		{"s1", `[{"sessionId":"s1","status":"waiting","waitingFor":"a prompt"}]`, true},
		{"s1", `[{"sessionId":"s1","status":"idle"}]`, false},
		{"s1", `[{"sessionId":"s2","status":"busy"}]`, false},
		{"s1", "", false},
		{"", `[{"sessionId":"","status":"busy"}]`, false},
	} {
		if got := Listed(c.sid, c.listing); got != c.want {
			t.Errorf("Listed(%q, %q) = %v, want %v", c.sid, c.listing, got, c.want)
		}
	}
}
