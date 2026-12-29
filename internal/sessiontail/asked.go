package sessiontail

import (
	"regexp"

	"github.com/redscaresu/swarm-dev/internal/pyjson"
)

// askedNotProse is what a message quotes and does not ask: a fenced code block, one with no close
// running to the message's end, a quoted line, and an inline code span, such as `stalled?`.
var askedNotProse = regexp.MustCompile("(?ms)^[ \\t]*```.*?(?:^[ \\t]*```|\\z)|^[ \\t]*>[^\\n]*|`[^`\\n]*`")

// askedQuestion is a sentence that ends in a question mark, with any closing quotes, brackets or
// emphasis after it. A ? inside a word, such as a URL's query, ends none.
var askedQuestion = regexp.MustCompile(`\?["'”’)\]*_]*(?:\s|$)`)

// Asked reports whether the session log at path ends its turn (Ended) on a message that asks a
// question: its text, with code and quoted lines left out, holds a sentence that ends in a question
// mark. It tells an agent that stopped for an answer from one that ended its turn to wait on its own
// background task, whose message states that and asks nothing.
// ponytail: a question put with no question mark ("tell me which") reads as none, so its wait holds as
// it did before Asked; add its words here if one is missed.
func Asked(r Reader, path string) bool {
	m, ended := endedMessage(r, path)
	return ended && asksQuestion(field(m, "content"))
}

// asksQuestion is Asked's read of a message's content: a string, or a list whose text blocks count.
func asksQuestion(content any) bool {
	switch c := content.(type) {
	case string:
		return askedQuestion.MatchString(askedNotProse.ReplaceAllLiteralString(c, ""))
	case []any:
		for _, x := range c {
			if o, isObject := x.(pyjson.Object); isObject && isString(field(o, "type"), "text") && asksQuestion(field(o, "text")) {
				return true
			}
		}
	}
	return false
}
