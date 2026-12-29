package sessiontail

import (
	"encoding/json"
	"testing"
)

// askedEntry is an assistant entry that ended its turn on text.
func askedEntry(t *testing.T, text string) string {
	t.Helper()
	b, err := json.Marshal(text)
	if err != nil {
		t.Fatal(err)
	}
	return `{"type":"assistant","message":{"model":"m","stop_reason":"end_turn","content":[{"type":"thinking","thinking":"Is this right?"},{"type":"text","text":` + string(b) + `}]}}`
}

// TestAsked goes red if someone stops reading a question that is not the message's last line, or one
// that closes in a bracket, quote or emphasis; reads one in code, a quoted line, a URL or the message's
// thinking; or reads a question in a turn that has not ended.
func TestAsked(t *testing.T) {
	for _, c := range []struct {
		name, text string
		want       bool
	}{
		{"a question", "Should I fix it here?", true},
		{"questions, then what still runs", "Two questions:\n1. Fix `a.sh` here?\n2. Name it in touches?\n\nThe tests still run.", true},
		{"a question in bold", "**May I push?** I hold until then.", true},
		{"a question in brackets", "I stopped (is that right?).\nWhich one (a or b?)", true},
		{"a question after a code block", "```\nmake test\n```\nRun it again?", true},
		{"it waits on its shell", "The tests run in the background. I'll push once they end.", false},
		{"code that holds a question", "The line reads `stalled? yes` until the run ends.", false},
		{"a fenced block with a question", "It printed:\n```\nContinue?\n```\nI wait on the run.", false},
		{"a fenced block with no close", "It printed:\n```\nContinue?\n", false},
		{"a quoted question", "> Is it done?\n\nNot yet: the run goes on.", false},
		{"a URL's query", "See https://example.com/a?b=c while the run goes on.", false},
		{"no text", "", false},
	} {
		if got := Asked(&memReader{log: askedEntry(t, c.text) + "\n"}, "log"); got != c.want {
			t.Errorf("%s: Asked = %v, want %v", c.name, got, c.want)
		}
	}
	question := askedEntry(t, "Should I?") + "\n"
	if !Asked(&memReader{log: question + systemEntry + "\n"}, "log") {
		t.Error("a question, then a system entry: not asked, want asked")
	}
	if Asked(&memReader{log: question + promptEntry + "\n"}, "log") {
		t.Error("a question that was answered: asked, want not asked")
	}
	if !Asked(&memReader{log: `{"type":"assistant","message":{"stop_reason":"end_turn","content":"Which one?"}}` + "\n"}, "log") {
		t.Error("content that is a string: not asked, want asked")
	}
	if Asked(errReader{}, "log") {
		t.Error("an unreadable log: asked, want not asked")
	}
}
