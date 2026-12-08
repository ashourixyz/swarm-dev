package sessions

import (
	"bytes"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/pyjson"
)

// Listed is the first half of agents.sh's session_took: true when listing, the text of
// `claude agents --json` ("" for none), shows session sid busy or waiting. False for a sid of "".
func Listed(sid, listing string) bool {
	st, ok := SessionState(sid, listing)
	return ok && (st.Status == StateBusy || st.Status == StateWaiting)
}

// PromptHolds is the second half of agents.sh's session_took, over data, a session log's bytes past
// the mark: true when a line of data is a user prompt (IsPrompt), not a Task subagent's entry
// (isSidechain), whose text holds line, each run of whitespace in both read as one space, as Python's
// " ".join(s.split()) gives it. The text is the message's content, or the text blocks of a content
// list joined by spaces, so a tool result holds no text. False for a line that is all whitespace.
//
// Lines end at "\n" alone, as Python's binary file gives them. A line that is no JSON object, or is
// not UTF-8, is skipped. Python's json.loads of bytes also reads a line in UTF-16, one with a UTF-8
// byte order mark and one holding a surrogate's three bytes; such a line is skipped here, and Claude
// Code writes none of them. The error is IsPrompt's,
// or entry's for a line nested past pyjson's limit, where the Python raised and so failed.
func PromptHolds(data []byte, line string) (bool, error) {
	want := pyWords(line)
	if want == "" {
		return false, nil
	}
	for _, l := range bytes.SplitAfter(data, []byte("\n")) {
		d, err := entry(string(l))
		if err != nil {
			return false, err
		}
		if d == nil || !isText(get(d, "type"), "user") || truthy(get(d, "isSidechain")) {
			continue
		}
		p, err := IsPrompt(d)
		if err != nil {
			return false, err
		}
		if p && strings.Contains(pyWords(promptText(d)), want) {
			return true, nil
		}
	}
	return false, nil
}

// promptText is the text session_took matches in the user entry d, which IsPrompt has read, so its
// message is an object or unset: str() of its content, or of each text block's text joined by spaces
// when the content is a list, "" for content that is unset or empty.
func promptText(d pyjson.Object) string {
	var c any
	if m, ok := get(d, "message").(pyjson.Object); ok {
		c = get(m, "content")
	}
	list, ok := c.([]any)
	if !ok {
		if !truthy(c) {
			return ""
		}
		return pyStr(c)
	}
	texts := []string{}
	for _, x := range list {
		if o, ok := x.(pyjson.Object); ok && isText(get(o, "type"), "text") {
			t := ""
			if v := get(o, "text"); truthy(v) {
				t = pyStr(v)
			}
			texts = append(texts, t)
		}
	}
	return strings.Join(texts, " ")
}

// pyWords is Python's " ".join(s.split()): s's words, split at Python's whitespace, joined by one space.
func pyWords(s string) string {
	return strings.Join(strings.FieldsFunc(s, pySpace), " ")
}
