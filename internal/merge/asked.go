package merge

// asked.go is what merge makes of the user's own words, which --asked-file names a file of: the words
// cleaned, and the field that carries them on each of the run's merge lines in events.tsv.
// It also holds the refusal such a run gives a PR that changes the plugin's manifest (AskedPluginWhy).
// AskedMoneyLine and AskedProtectedLine are the lines for the holds it goes past.

import (
	"net/url"
	"slices"
	"strings"
)

// AskedStdin is the --asked-file path that reads the words from stdin.
const AskedStdin = "-"

// askedField starts the field, and askedSep is internal/events' Sep, which this package may not import.
const (
	askedField = "asked="
	askedSep   = " ~~ "
)

// askedRelease ends each of AskedPluginWhy's refusals: the route a version bump merges by.
const askedRelease = "; a version bump merges with swarm.sh merge --release"

// The start and the end of the line for each hold an --asked-file run goes past. The end never says
// merged, as a later refusal may still end the run.
const (
	askedLine   = "asked: "
	askedLifted = ", lifted on the user's words"
)

// askedBreaks makes each byte events.tsv makes a space in every column one.
var askedBreaks = strings.NewReplacer("\t", " ", "\n", " ", "\r", " ")

// AskedWords is text, what file holds, cleaned as internal/events cleans an outcome (tab, LF and CR to
// spaces, then each askedSep to a space, until none is left, a trailing one too) and trimmed. why is the
// refusal of words that clean down to nothing, "" for none.
func AskedWords(file, text string) (words, why string) {
	words = askedBreaks.Replace(text)
	cut := strings.TrimSuffix(askedSep, " ")
	for strings.Contains(words, askedSep) || strings.HasSuffix(words, cut) {
		words = strings.TrimSuffix(strings.ReplaceAll(words, askedSep, " "), cut)
	}
	if words = strings.TrimSpace(words); words == "" {
		return "", routeAsked + ": " + askedName(file) + " holds no words once tabs, newlines and the field separator are taken out"
	}
	return words, ""
}

// AskedUnread is the refusal of an --asked-file that cannot be read.
func AskedUnread(file, why string) string {
	return routeAsked + ": cannot read " + askedName(file) + ": " + why
}

// askedName is file as a refusal names it.
func askedName(file string) string {
	if file == AskedStdin {
		return "stdin"
	}
	return file
}

// AskedField is the merge line's field for words, which AskedWords cleaned: query-escaped, so the value
// has no whitespace and no control character, and no reader of the outcome sees the words.
func AskedField(words string) string {
	return askedField + url.QueryEscape(words)
}

// AskedMoneyLine is the line for the costs: hold lifted on story slug, whose costs: is any value but none.
func AskedMoneyLine(slug string) string { return askedLine + slug + " costs money" + askedLifted }

// AskedProtectedLine is the line for target's protected-path hold lifted, path the first one it changes.
func AskedProtectedLine(target, path string) string {
	return askedLine + target + " changes " + path + ", a protected path" + askedLifted
}

// AskedPluginWhy is why an --asked-file run may not merge the PR at url, "" when it may: files, the PR's
// files at head as GuardPinnedFiles gives them (a renamed file's old path on a line of its own), name
// routePluginFile in any case of letters. With ok false the list could not be read and files is why, so
// it refuses: whether the PR changes that file is then unknown.
func AskedPluginWhy(url, head, files string, ok bool) string {
	if !ok {
		return routeAsked + ": cannot tell whether " + url + " changes " + routePluginFile + " (its files at " +
			cutRunes(head, shortSHA) + " could not be read: " + files + ")" + askedRelease
	}
	if slices.ContainsFunc(protectedHoldPaths(files), func(path string) bool { return strings.EqualFold(path, routePluginFile) }) {
		return routeAsked + ": " + url + " changes " + routePluginFile + askedRelease
	}
	return ""
}
