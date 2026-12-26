package guard

import "strings"

// askedRule is the name the rule on --asked registers under.
const askedRule = "asked"

// askedWord is the word an agent's command must not hold: the start of the flag that merges a PR past
// the user's holds, so each longer spelling of the flag holds it too.
const askedWord = "--asked"

// askedRefusal is the rule's whole message.
const askedRefusal = "merge-guard: --asked merges past the user's holds, and only the lead runs it; to write the word, " +
	"put it in a file (the Write tool, git commit -F, gh --body-file)"

func init() {
	register(Rule{Name: askedRule, FailClosed: true, StoriesOnly: true, Check: askedCheck})
}

// askedCheck refuses an agent's call whose code holds askedWord, whatever program the word goes to, a
// mention included, and passes every call of the lead's. It reads the code as text, its line
// continuations, quotes and backslashes dropped, so the word inside a bash -c or eval argument is seen
// however it is quoted. It is the second check after merge's own on the calling pane, no wall: a word
// the shell builds as it runs, from a variable say, gets past it.
func askedCheck(c Call) error {
	if !c.Agent {
		return nil
	}
	code := mergeRulesUnquote.Replace(strings.ReplaceAll(c.Code, "\\\n", ""))
	if !strings.Contains(code, askedWord) {
		return nil
	}
	return &Blocked{form: askedWord, text: askedRefusal}
}
