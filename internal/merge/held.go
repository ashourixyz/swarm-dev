package merge

import "fmt"

// Held is why internal/merge puts a PR under no HLD: a clause worded so that `held: <reason>` reads as
// a sentence, with the PR as its subject or a file named. It is a struct, not a string, so a Held never
// goes where the HLD path goes without a call the compiler sees. The zero Held is no reason: a rule
// that gives an HLD, or an error, gives the zero Held beside it.
type Held struct {
	why string
}

// String is the reason's text. The zero Held's is "", and a caller never shows it.
func (h Held) String() string { return h.why }

// heldFor is the Held whose text is format with a, as fmt.Sprintf writes it.
func heldFor(format string, a ...any) Held {
	return Held{why: fmt.Sprintf(format, a...)}
}
