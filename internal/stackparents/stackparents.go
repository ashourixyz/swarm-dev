// Package stackparents reads the parents a stacked PR names: the PR URLs after `Merge after` on a
// line of its body, which a stacked build's brief has its builder write. Until the PR merges the base
// in after a parent merged, its diff holds that parent's commits too.
// It reads nothing and writes nothing: the caller passes the body.
package stackparents

import (
	"regexp"
	"strings"
)

// marker is the words a stacked PR's body puts before its parents' PR URLs.
const marker = "Merge after"

// wordTrim is what is cut from each end of a word after the marker: backticks, quotes, brackets and the
// punctuation that may end a sentence.
const wordTrim = "`\"()[]<>.;:*"

// prURL is a GitHub PR URL and nothing else.
var prURL = regexp.MustCompile(`^https://github\.com/[^/\s]+/[^/\s]+/pull/[0-9]+$`)

// Words is each word that a line of body holds after its first "Merge after", in the body's order, with
// wordTrim cut from both ends. Commas separate words as spaces do. A body with no such line gives nil.
func Words(body string) []string {
	var out []string
	for _, line := range strings.Split(body, "\n") {
		_, after, ok := strings.Cut(line, marker)
		if !ok {
			continue
		}
		for _, w := range strings.Fields(strings.ReplaceAll(after, ",", " ")) {
			out = append(out, strings.Trim(w, wordTrim))
		}
	}
	return out
}

// Parents is each GitHub PR URL among body's Words, once each, in the order the body first names it. A
// word that is not a PR URL is skipped. own, the PR's own URL, is never one of its parents. A body that
// names no parent gives nil.
func Parents(body, own string) []string {
	var out []string
	seen := map[string]bool{own: true}
	for _, w := range Words(body) {
		if prURL.MatchString(w) && !seen[w] {
			seen[w] = true
			out = append(out, w)
		}
	}
	return out
}
