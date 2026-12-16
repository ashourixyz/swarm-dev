package release

// docs.go is release_docs and docs_none (bin/lib/merge.sh): a release ships its docs. When code
// changed since origin's tag and README.md, AGENTS.md and docs/ did not, merge --release refuses,
// unless the PR body gives a reason on a Docs: none line.

import (
	"errors"
	"regexp"
	"slices"
	"strings"
)

// docsNoneForms is DOCS_NONE_FORMS: the Docs: none line's forms, as each refusal names them.
const docsNoneForms = "a line 'Docs: none — ' and why no doc changes (a '- ' or '* ' bullet before it, or - or -- for the dash, also do; not in a ``` block or a > quote)"

const (
	// docsRefused starts every refusal, as merge_fail is given it.
	docsRefused = "--release: "
	// docsWhyGo is what a refusal adds when PluginRepo cannot answer, so the Go tree counted as code.
	docsWhyGo = " (the Go tree counts as code in every repo, as the plugin's plugin.json names no GitHub repository)"
	// docsFence starts a ``` fence line, after any leading blanks.
	docsFence = "```"
	// docsExclude starts a pathspec that leaves a board path out of the docs diff.
	docsExclude = ":(exclude)"
)

var (
	// docsCode is the code every repo's release checks, and docsGoCode (RELEASE_GO_CODE) the Go tree
	// that counts as code too in this plugin's own repo.
	docsCode   = []string{"bin", "commands", "hooks"}
	docsGoCode = []string{"cmd", "internal", "go.mod"}
	// docsDocs is where a release's docs are.
	docsDocs = []string{"README.md", "AGENTS.md", "docs"}
	// docsLine is a Docs: none line up to its reason, as docs_none's awk match takes it: leftmost-longest.
	docsLine = regexp.MustCompilePOSIX(`^([-*] +)?Docs: none +(—|--?) +`)
	// docsPlaceholder is a reason that is a <placeholder>, like the one the docs show.
	docsPlaceholder = regexp.MustCompile(`^<[^>]*>$`)
	// docsCommandsText is a commands/ file's own text, at any depth, as release_docs' grep matches it.
	docsCommandsText = regexp.MustCompile(`^commands/.*\.md$`)
)

// DocsInput is what the docs gate reads besides git.
type DocsInput struct {
	Repo    string // owner/repo, as the PR's URL has it
	Body    string // the PR's body, as a command substitution holds it
	Base    string // the base branch, which the refusals and Tag name
	Commit  string // RELEASE_BASE: the base's commit the release check fetched, where both diffs end
	Version string // the base's version: origin's tag v<Version> is where both diffs start
	// Tag is that tag's commit as the release check read it, "" when it read none: Docs then reads it
	// with Tag.
	Tag string
	// BoardPaths are board_paths' lines: the board's own paths, which are never docs.
	BoardPaths []string
}

// Docs is release_docs: nil when the release ships its docs, else the refusal as merge_fail is
// given it. A Docs: none line in the body (docsNone) passes before anything is read. With no tag
// given, Tag reads origin's, and its why refuses. Then `git diff --name-only <tag> <commit>` over the
// code: bin/, commands/ and hooks/, and the Go tree too in this plugin's own repo, and in every repo
// when PluginRepo cannot answer, which the refusal then names. That is no Own: the docs gate fails
// closed to counting more code, where Own reads a failed PluginRepo as foreign. No code changed, or
// only commands/**.md, which is the commands' own text, passes. Else a change to README.md, AGENTS.md
// or docs/, the board's paths aside, passes, and none refuses. A diff that fails or is cut at gitBound
// refuses.
func (d Deps) Docs(in DocsInput) error {
	if docsNone(in.Body) {
		return nil
	}
	tag := in.Tag
	if tag == "" {
		t, err := d.Tag(in.Base, in.Commit, in.Version, ", or give the PR body "+docsNoneForms)
		if err != nil {
			return errors.New(docsRefused + err.Error())
		}
		tag = t
	}
	paths, why := d.docsCodePaths(in.Repo)
	failed := errors.New(docsRefused + "git cannot diff v" + in.Version + " with origin/" + in.Base)
	code, ok := d.docsDiff(tag, in.Commit, paths)
	if !ok {
		return failed
	}
	if code == "" || docsCommandsOnly(code) {
		return nil
	}
	paths = slices.Clone(docsDocs)
	for _, p := range in.BoardPaths {
		paths = append(paths, docsExclude+strings.TrimSuffix(p, "/"))
	}
	docs, ok := d.docsDiff(tag, in.Commit, paths)
	if !ok {
		return failed
	}
	if docs != "" {
		return nil
	}
	return errors.New(docsRefused + strings.ReplaceAll(code, "\n", ", ") + " changed since v" + in.Version +
		" but README.md, AGENTS.md and docs/ did not" + why + ": land a docs PR first, or give the PR body " + docsNoneForms)
}

// docsCodePaths is the code the gate diffs for repo, and what a refusal adds about it. The Go tree
// counts in this plugin's own repo (repo lower-cased as tr does, as Own compares it) and, with
// docsWhyGo, in every repo when PluginRepo cannot answer.
func (d Deps) docsCodePaths(repo string) (paths []string, why string) {
	own, ok := d.Reads.PluginRepo()
	switch {
	case !ok:
		return slices.Concat(docsCode, docsGoCode), docsWhyGo
	case strings.TrimRight(nonfixRulesLower(repo), "\n") == own:
		return slices.Concat(docsCode, docsGoCode), ""
	}
	return docsCode, ""
}

// docsDiff is `git diff --name-only <from> <to> -- <paths>` as a command substitution captures it,
// git's quoting of unusual paths kept; ok is false when git fails or is cut at gitBound.
func (d Deps) docsDiff(from, to string, paths []string) (string, bool) {
	r, answered := d.Git(append([]string{"diff", "--name-only", from, to, "--"}, paths...)...)
	if !answered || r.Code != 0 {
		return "", false
	}
	return nonfixRulesSubst(r.Stdout), true
}

// docsCommandsOnly is true when every line of code, a non-empty diff's names, is a commands/ file's
// own text, slashes in its path too.
func docsCommandsOnly(code string) bool {
	for _, p := range strings.Split(code, "\n") {
		if !docsCommandsText.MatchString(p) {
			return false
		}
	}
	return true
}

// docsNone is docs_none over body: true when a line, its one trailing CR dropped, is a Docs: none
// line (docsLine) whose reason, its trailing blanks and tabs off, is more than one byte (awk's length
// counts bytes on macOS awk and mawk) and no <placeholder>. A line that starts with ```, after any
// blanks, opens or closes a fence, and no line inside one counts; nor does a > quote, which the
// match's ^ already skips. NUL bytes are dropped first, as bash's command substitution of the body
// drops them.
func docsNone(body string) bool {
	fence := false
	for _, line := range strings.Split(strings.ReplaceAll(body, "\x00", ""), "\n") {
		line = strings.TrimSuffix(line, "\r")
		if strings.HasPrefix(strings.TrimLeft(line, " "), docsFence) {
			fence = !fence
			continue
		}
		m := docsLine.FindStringIndex(line)
		if fence || m == nil {
			continue
		}
		if r := strings.TrimRight(line[m[1]:], " \t"); len(r) > 1 && !docsPlaceholder.MatchString(r) {
			return true
		}
	}
	return false
}
