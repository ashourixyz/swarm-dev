package report

// Lower is Python's str.lower(), as pyLower gives it: each code point's simple lowercase, but İ
// gives i and U+0307, and Σ gives ς at a word's end.
func Lower(s string) string { return pyLower(s) }
