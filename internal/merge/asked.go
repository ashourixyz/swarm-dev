package merge

// asked.go is what merge makes of the user's own words, which --asked-file names a file of: the words
// cleaned, and the field that carries them on each of the run's merge lines in events.tsv.
// It also holds the refusal such a run gives a PR that changes the plugin's manifest (AskedPluginWhy).
// AskedGrantLine is the line such a run says when it goes past merge = human's no-grant hold.

import (
	"net/url"
	"slices"
	"strings"
)

// AskedStdin is the --asked-file path that reads the words from stdin.
const AskedStdin = "-"

// AskedFlag is the flag, as HoldDiff.Route names an --asked-file run's.
const AskedFlag = routeAsked

// askedField starts the field, and askedSep is internal/events' Sep, which this package may not import.
const (
	askedField = "asked="
	askedSep   = " ~~ "
)

// askedRelease ends each of AskedPluginWhy's refusals: the route a version bump merges by.
const askedRelease = "; a version bump merges with swarm.sh merge --release"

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

// AskedGrantLine is what an --asked-file run says and logs under target, the item merged or the URL of a PR
// none lists, when it goes past merge = human's hold on a PR no HLD grant covers, or whose grant could not be
// read. A refusal may still follow it, so it never says merged, and it holds no words a reader of the log
// takes for a PR that waits on the user or a refused merge (internal/prqueue's UserMerges, internal/next's
// MergeRefused).
func AskedGrantLine(target string) string {
	return "asked: " + target + " has no merge grant it could read under merge = human, lifted on the user's words"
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

// AskedUnlisted is what AskedUnlistedWhy judges about a PR that an --asked-file run found on no prs: line
// (RouteFound.Unlisted).
type AskedUnlisted struct {
	URL     string   // the PR's URL
	HeadRef string   // the PR's head branch, or - when gh named none
	Unread  string   // what of the board could not be read, "" when all of it was
	Listed  []string // each board item whose prs: line names URL in canonical form, as "story <slug>" or "epic <slug>"
}

// AskedUnlistedWhy is why p may not merge as a PR no story or epic lists, "" when it may. No review agent
// has read such a PR, so it refuses unless the board says for certain that nothing lists it: a board that
// could not all be read, an item that lists the PR, a builder's branch (story/<slug>), whose story may
// have no prs: line yet, and a branch gh did not name, which may be one.
func AskedUnlistedWhy(p AskedUnlisted) string {
	pre := routeAsked + ": "
	slug, builders := strings.CutPrefix(p.HeadRef, leadStoryBranch)
	switch {
	case p.Unread != "":
		return pre + "cannot read " + p.Unread + ", so whether a story or epic lists " + p.URL + " is unknown"
	case len(p.Listed) > 0:
		return pre + p.Listed[0] + " lists " + p.URL + " on its prs: line, so it does not merge as unlisted"
	case builders:
		return pre + p.URL + " is on " + p.HeadRef + ", a builder's branch: run swarm.sh review " + slug + " " + p.URL + " first"
	case p.HeadRef == "" || p.HeadRef == routeNoEpic:
		return pre + "gh named no head branch for " + p.URL + ", so whether it is a builder's is unknown"
	}
	return ""
}

// AskedUnlistedLine is the line merge prints and logs, under the PR's URL, for a PR AskedUnlistedWhy lets
// go on.
func AskedUnlistedLine(url string) string {
	return "asked: no story or epic lists " + url + ", lifted on the user's words"
}

// The start and the end of the line for each hold an --asked-file run goes past. The end never says
// merged, as a later refusal may still end the run.
const (
	askedLine   = "asked: "
	askedLifted = ", lifted on the user's words"
)

// AskedMoneyLine is the line for the costs: hold lifted on story slug, whose costs: is any value but none.
func AskedMoneyLine(slug string) string { return askedLine + slug + " costs money" + askedLifted }

// AskedProtectedLine is the line for target's protected-path hold lifted, path the first one it changes.
func AskedProtectedLine(target, path string) string {
	return askedLine + target + " changes " + path + ", a protected path" + askedLifted
}
