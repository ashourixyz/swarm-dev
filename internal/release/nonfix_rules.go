package release

import (
	"errors"
	"regexp"
	"slices"
	"strings"
)

// NonFixRule is the patch gate's rule version, bash's NON_FIX_RULE before the gate moved here. It is
// in the cache file's name and the release memo's key. A change to what counts as a fix bumps it, so
// no answer kept under the old rule is read.
const NonFixRule = "5"

// BotPinFiles are the lock and manifest files, by name at any depth, that a dependency bot's version
// bump may change beside the workflows and actions under .github/ (BOT_PIN_FILES).
var BotPinFiles = []string{
	"go.mod", "go.sum", "package.json", "package-lock.json", "npm-shrinkwrap.json", "yarn.lock", "pnpm-lock.yaml",
	"requirements.txt", "poetry.lock", "uv.lock", "Pipfile", "Pipfile.lock", "pyproject.toml", "Cargo.toml", "Cargo.lock", "Gemfile",
	"Gemfile.lock", "composer.json", "composer.lock", ".terraform.lock.hcl",
}

// NonFixRow is one row of the patch gate's walk, one change on the first-parent line, oldest first.
// Base and Parent are full SHAs, or "-" for none. Number, Head and Author are its merged PR's, all ""
// when no merged PR has the commit; Author is "-" when gh names none.
type NonFixRow struct {
	Change string // the commit
	Base   string // where its story file is read: its parent for a merge, else the last listed PR's commit before it
	Parent string // its first parent; "-" at a shallow clone's edge
	Number string
	Head   string
	Author string
}

var (
	// nonfixRulesFixMain is a fix-main build's head: fix_main writes no other name, so a planner's
	// slug such as fix-main-docs is no fix.
	nonfixRulesFixMain = regexp.MustCompile(`^story/fix-main-[0-9a-f]{7}$`)
	// nonfixRulesStory is a story branch's head, with its slug.
	nonfixRulesStory = regexp.MustCompile(`^story/([a-z0-9-]+)$`)
	// nonfixRulesTrailer is a Patch-touches trailer, its PR's number and path, on a line of its own
	// anywhere in a commit's message: GitHub's squash of a PR of several commits leaves each one's
	// trailers mid-message, where git interpret-trailers reads none.
	nonfixRulesTrailer = regexp.MustCompile(`(?m)^Patch-touches: #([1-9][0-9]*) +([^ \t\r\n](?:.*[^ \t\r\n])?)[ \t\r]*$`)
)

// nonfixRulesBoard starts the head branch of a board PR, the one kind whose Patch-touches count.
const nonfixRulesBoard = "board/"

// PatchTouch is one tests/ path a Patch-touches trailer lets a port: true PR change unlisted: the PR's
// number and the path.
type PatchTouch struct {
	Number, Path string
}

// PatchTouches is the Patch-touches trailers of a range, each with the commit it is on, or "" for one
// whose commit gh lists no merged PR for yet: that one is not counted, and an answer that turns on it
// is not cached.
type PatchTouches map[PatchTouch]string

// What a bot's login and branch prefix are, as gh pr list names them (bot_bump).
const (
	nonfixRulesDependabot = "app/dependabot"
	nonfixRulesRenovate   = "app/renovate"
)

// nonfixRulesBotPrefix is each bot's branch prefix, by its login.
var nonfixRulesBotPrefix = map[string]string{nonfixRulesDependabot: "dependabot/", nonfixRulesRenovate: "renovate/"}

// The pathspecs the rules pass to git.
const (
	nonfixRulesTests      = "tests/"
	nonfixRulesNoTests    = ":(exclude)tests/"
	nonfixRulesNoGitHub   = ":(exclude).github/"
	nonfixRulesNoWorkflow = ":(exclude).github/workflows/"
	nonfixRulesNoActions  = ":(exclude).github/actions/"
	nonfixRulesNoPinGlob  = ":(exclude,glob)**/"
)

// nonfixRulesShort is how many characters of a SHA a line shows.
const nonfixRulesShort = 7

// Own is plugin_own <repo>: true when repo, lower-cased as tr does, is this plugin's own repo
// (Reads.PluginRepo). It is false for any other repo, and when PluginRepo cannot answer, so a rule for
// the own repo alone fails closed to the rule every repo has. The lower-casing is ASCII's, as tr's is
// in the C locale; a GitHub owner/name is ASCII.
func (d Deps) Own(repo string) bool {
	own, ok := d.Reads.PluginRepo()
	if !ok {
		return false
	}
	// tr reads a here-string, whose newline the command substitution takes off with the rest.
	return strings.TrimRight(nonfixRulesLower(repo), "\n") == own
}

// nonfixRulesLower is s with A to Z made a to z, and every other byte kept.
func nonfixRulesLower(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + 'a' - 'A'
		}
	}
	return string(b)
}

// JudgeChange is one pass of non_fix_change's loop over r, a change of the walk that starts at from:
// the line it prints, "" for a fix, and keep, false when the answer must not be cached. own is Own of
// the gate's repo. The rules, in order:
//   - no merged PR has the commit, or it sits at a shallow clone's edge: a line, not cached;
//   - a fix-main build (story/fix-main-<sha7> exactly) is a fix;
//   - in the own repo, a change only under tests/ (the board's files aside) is a fix;
//   - in any repo, a dependency bot's version bump is a fix (nonfixRulesBotBump);
//   - a head that is no story/<slug> is refused;
//   - else the story file is read at Base, as the planner left it: fix: true is a fix unless the file
//     moved since (nonfixRulesStoryMoved); any other fix: value is refused whatever port: says; with
//     no fix:, the own repo's port: true passes the same moved check and then needs every tests/ path
//     it changes in the story's touches (unlisted), or named for its PR by a Patch-touches trailer
//     (accepts).
//
// used is an `accepted:` line for each trailer the change needed, in git's order of their paths.
//
// A git call cut at gitBound reads as that call failing, and the answer is then not cached.
func (d Deps) JudgeChange(own bool, from string, r NonFixRow, accepts PatchTouches) (line string, used []string, keep bool) {
	j := nonfixRulesJudge{d: d, keep: true, accepts: accepts}
	line = j.judge(own, from, r)
	return line, j.used, j.keep
}

// nonfixRulesJudge is one change's judging: keep goes false when the answer must not be cached, and
// used gains a line for each of accepts it needed.
type nonfixRulesJudge struct {
	d       Deps
	keep    bool
	accepts PatchTouches
	used    []string
}

// git runs one git call through Deps.Git; a cut call also makes the answer one not to cache.
func (j *nonfixRulesJudge) git(args ...string) (code int, out string, answered bool) {
	res, answered := j.d.Git(args...)
	if !answered {
		j.keep = false
		return -1, "", false
	}
	return res.Code, res.Stdout, true
}

// judge is JudgeChange's body.
func (j *nonfixRulesJudge) judge(own bool, from string, r NonFixRow) string {
	if r.Number == "" {
		j.keep = false
		return nonfixRulesCut(r.Change) + ": no merged PR has this commit"
	}
	line := nonfixRulesCut(r.Change) + " #" + r.Number + " " + r.Head + ":"
	// A commit with no parent to read is a shallow clone's edge: the commits the clone never fetched
	// may hold non-fixes, so it prints whatever its head.
	if r.Parent == "-" {
		j.keep = false
		return line + " git cannot read the commit before it"
	}
	if nonfixRulesFixMain.MatchString(r.Head) {
		return ""
	}
	if own {
		if only, _ := j.testsOnly(r.Parent, r.Change); only {
			return ""
		}
	}
	if j.botBump(r) {
		return ""
	}
	m := nonfixRulesStory.FindStringSubmatch(r.Head)
	if m == nil {
		return line + " not a story or fix-main branch"
	}
	p := j.d.BoardRel + "stories/" + m[1] + ".md"
	// No listed PR's commit to stand on: from may be one of this PR's own commits.
	if r.Base == "-" {
		j.keep = false
		return line + " its base is not known: " + nonfixRulesCut(from) + " is no listed PR's commit"
	}
	// A read that passes commits no PR lists rests on gh's list being whole: never cached.
	at := "before the merge"
	if r.Parent != r.Base {
		at = "at " + nonfixRulesCut(r.Base) + ", the last listed PR before it"
		j.keep = false
	}
	code, txt, answered := j.git("show", r.Base+":"+p)
	if !answered || code != 0 {
		// A base git cannot read (a shallow clone) is no answer: printed, but not cached.
		if code, _, answered := j.git("rev-parse", "-q", "--verify", r.Base+"^{commit}"); answered && code == 0 {
			return line + " no " + p + " " + at
		}
		j.keep = false
		return line + " git cannot read the commit before it"
	}
	txt = nonfixRulesSubst(txt)
	return j.story(own, line, p, at, txt, r)
}

// story is the judge's rules for a story file read at the base, with text its bytes.
func (j *nonfixRulesJudge) story(own bool, line, p, at, txt string, r NonFixRow) string {
	v := nonfixRulesValue(j.d.Reads.FMText(txt, "fix"))
	if v == "true" {
		if why := j.storyMoved(p, r.Base, r.Parent); why != "" {
			return line + " " + why
		}
		return ""
	}
	if v != "" {
		return line + " " + p + " had fix: " + nonfixRulesDropControls(v) + " " + at + ", not true"
	}
	if !own {
		return line + " " + p + " had no fix: true " + at
	}
	v = nonfixRulesValue(j.d.Reads.FMText(txt, "port"))
	if v == "" {
		return line + " " + p + " had no fix: true or port: true " + at
	}
	if v != "true" {
		return line + " " + p + " had port: " + nonfixRulesDropControls(v) + " " + at + ", not true"
	}
	if why := j.storyMoved(p, r.Base, r.Parent); why != "" {
		return line + " " + why
	}
	// A port: true story's tests/ changes must all be files its touches list at the base, or ones a
	// Patch-touches trailer names for this PR.
	paths, ok := j.unlisted(r.Parent, r.Change, txt)
	if !ok {
		j.keep = false
		return line + " port: true, but git cannot list the tests/ files it changes, or " + p + "'s touches cannot be read"
	}
	if paths = j.unaccepted(r.Number, paths); len(paths) > 0 {
		return line + " port: true, but it changes " + nonfixRulesDropControls(paths[0]) + ", not in " + p + "'s touches " + at
	}
	return ""
}

// storyMoved is story_moved <p> <base> <parent>: why the story file p's fix: or port: at base does
// not stand for a change whose first parent is parent, or "" when it does. It stands when base is
// parent, or no commit between them on the first-parent line touched the file, or the one that did
// deleted it. A cut check of that one commit reads as the history read failing: bash's failed check
// read as a deletion, which would pass a change git never answered for.
func (j *nonfixRulesJudge) storyMoved(p, base, parent string) string {
	if parent == base {
		return ""
	}
	unread := "git cannot read " + p + "'s history before the merge"
	code, out, answered := j.git("rev-list", "--first-parent", "--full-history", base+".."+parent, "--", p)
	if !answered || code != 0 {
		return unread
	}
	b := nonfixRulesSubst(out)
	if b == "" {
		return ""
	}
	if !strings.Contains(b, "\n") {
		code, _, answered := j.git("rev-parse", "-q", "--verify", b+":"+p)
		if !answered {
			return unread
		}
		if code != 0 {
			return ""
		}
	}
	return p + " changed between " + nonfixRulesCut(base) + " and the merge"
}

// testsOnly is tests_only <parent> <change> <excludes>: true when change's diff from parent, past
// the board's excludes, changes files under tests/ and nothing else. known is false, and only with it,
// when git cannot answer: the judge reads that as no, and PortUnlisted as no answer.
func (j *nonfixRulesJudge) testsOnly(parent, change string) (only, known bool) {
	args := append([]string{"diff-tree", "--quiet", "-r", "--no-renames", parent, change, "--", ".", nonfixRulesNoTests}, j.d.Excludes...)
	if code, _, answered := j.git(args...); !answered || code != 0 {
		return false, answered && code == 1
	}
	code, _, answered := j.git("diff-tree", "--quiet", "-r", "--no-renames", parent, change, "--", nonfixRulesTests)
	return answered && code == 1, answered && (code == 0 || code == 1)
}

// botBump is bot_bump: true when r is a dependency bot's version bump. Its author is
// app/dependabot or app/renovate exactly, its head starts with that bot's branch prefix and has
// more after it, and its diff from its first parent, past the board's excludes, changes something
// and nothing but files under .github/workflows/ or .github/actions/ and files named in BotPinFiles.
// False when git cannot answer.
func (j *nonfixRulesJudge) botBump(r NonFixRow) bool {
	pre, ok := nonfixRulesBotPrefix[r.Author]
	if !ok || len(r.Head) <= len(pre) || !strings.HasPrefix(r.Head, pre) {
		return false
	}
	args := []string{"diff-tree", "--quiet", "-r", "--no-renames", r.Parent, r.Change, "--", ".", nonfixRulesNoWorkflow, nonfixRulesNoActions}
	for _, f := range BotPinFiles {
		args = append(args, nonfixRulesNoPinGlob+f)
	}
	if code, _, answered := j.git(append(args, j.d.Excludes...)...); !answered || code != 0 {
		return false
	}
	args = append([]string{"diff-tree", "--quiet", "-r", "--no-renames", r.Parent, r.Change, "--", "."}, j.d.Excludes...)
	code, _, answered := j.git(args...)
	return answered && code == 1
}

// BumpShips is whether r is a dependency bot's version bump (botBump) that changes a file outside
// .github/ and tests/, so what a project installs or builds: a bumped action or test tool ships nothing.
// known is false when git cannot answer.
func (d Deps) BumpShips(r NonFixRow) (ships, known bool) {
	j := nonfixRulesJudge{d: d, keep: true}
	if !j.botBump(r) {
		return false, j.keep
	}
	args := []string{"diff-tree", "--quiet", "-r", "--no-renames", r.Parent, r.Change, "--", ".", nonfixRulesNoGitHub, nonfixRulesNoTests}
	code, _, answered := j.git(append(args, d.Excludes...)...)
	return code == 1, answered && (code == 0 || code == 1)
}

// unlisted is port_unlisted <parent> <change> <story text>: each tests/ path change changes from
// parent (--no-renames, so both sides of a rename), in git's order, that is no file of an own-repo
// entry (Repo "") in the story's touches, compared byte for byte; none when every one is there. The
// judge names the first, and PortUnlisted gives them all. ok is false when git cannot list the paths or
// the touches cannot be read.
func (j *nonfixRulesJudge) unlisted(parent, change, txt string) (paths []string, ok bool) {
	code, out, answered := j.git("diff-tree", "-r", "-z", "--no-renames", "--name-only", parent, change, "--", nonfixRulesTests)
	if !answered || code != 0 {
		return nil, false
	}
	entries, err := j.d.Reads.Touches(txt)
	if err != nil {
		return nil, false
	}
	listed := map[string]bool{}
	for _, e := range entries {
		if e.Repo == "" {
			listed[e.File] = true
		}
	}
	for _, p := range strings.Split(out, "\x00") {
		if p != "" && !listed[p] {
			// The Python prints the path and a newline, which the command substitution takes off.
			paths = append(paths, nonfixRulesSubst(p))
		}
	}
	return paths, true
}

// unaccepted is paths without the ones a Patch-touches trailer names for PR number, each of which adds
// its line to used. A trailer whose commit has no merged PR yet takes no path out.
func (j *nonfixRulesJudge) unaccepted(number string, paths []string) (left []string) {
	for _, p := range paths {
		commit, named := j.accepts[PatchTouch{Number: number, Path: p}]
		if commit != "" {
			j.used = append(j.used, "accepted: #"+number+" "+nonfixRulesDropControls(p)+" (Patch-touches in "+nonfixRulesCut(commit)+")")
			continue
		}
		if named {
			j.keep = false
		}
		left = append(left, p)
	}
	return left
}

// PortUnlisted asks the judge's touches rule (unlisted) of a PR that has not merged, so merge can refuse
// it while a board PR can still mend the touches: branch is its head branch, and base and head the
// commits it would merge. The change judged is git's own merge of the two, as the gate will read it from
// the base. It gives the story's path and every tests/ path the PR changes that the story's touches at
// base do not list, and no path for a PR the gate lets through without that rule: a fix-main build, a
// branch that is no story/<slug>, a story with any fix: value or with no port: true, and a change only
// under tests/. It reads no Patch-touches trailer, as the touches can still be mended here. The caller
// asks only for the own repo (Own). The error is a read git or the touches did
// not answer, or a merge whose result is not known yet (merged): a wrong refusal would hold a good PR,
// so whatever is not known is an error, never a path. isList says whether a file is one whose conflicts
// swarm.sh merge resolves by keeping both sides.
func (d Deps) PortUnlisted(branch, base, head string, isList func(string) bool) (story string, paths []string, err error) {
	m := nonfixRulesStory.FindStringSubmatch(branch)
	if m == nil || nonfixRulesFixMain.MatchString(branch) {
		return "", nil, nil
	}
	j := nonfixRulesJudge{d: d, keep: true}
	story = d.BoardRel + "stories/" + m[1] + ".md"
	code, txt, answered := j.git("show", base+":"+story)
	if !answered || code != 0 {
		return story, nil, errors.New("git cannot read " + story + " at " + nonfixRulesCut(base) + ", the base")
	}
	txt = nonfixRulesSubst(txt)
	if nonfixRulesValue(d.Reads.FMText(txt, "fix")) != "" || nonfixRulesValue(d.Reads.FMText(txt, "port")) != "true" {
		return story, nil, nil
	}
	tree, err := j.merged(base, head, isList)
	if err != nil {
		return story, nil, err
	}
	only, known := j.testsOnly(base, tree)
	if only {
		return story, nil, nil
	}
	paths, ok := j.unlisted(base, tree, txt)
	if !known || !ok {
		return story, nil, errors.New("git cannot list the files it changes, or " + story + "'s touches cannot be read")
	}
	for i, p := range paths {
		paths[i] = nonfixRulesDropControls(p)
	}
	return story, paths, nil
}

// nonfixRulesMergeTree is the git merge-tree call PortUnlisted predicts the merge with. It pins how git
// follows renames to git's defaults, whatever the user's config says, as GitHub's merge reads none of it.
// -z ends the tree's ID and then each conflicted file with a NUL.
var nonfixRulesMergeTree = []string{"-c", "merge.renames=true", "-c", "merge.directoryRenames=conflict",
	"merge-tree", "--write-tree", "--name-only", "--no-messages", "-z"}

// merged is the tree git makes of merging head into base. A conflict (exit 1) is an error, as its tree
// holds files the resolution may drop and names git made up (tests/x~<sha>), and the PR cannot merge
// until its builder resolves it. One only in files isList takes is not: merge keeps both sides of those,
// so the merged PR changes the same paths this tree does.
func (j *nonfixRulesJudge) merged(base, head string, isList func(string) bool) (string, error) {
	code, out, answered := j.git(append(slices.Clone(nonfixRulesMergeTree), base, head)...)
	f := strings.Split(out, "\x00")
	if !answered || code != 0 && code != 1 || !nonfixOid.MatchString(f[0]) {
		return "", errors.New("git merge-tree cannot merge " + nonfixRulesCut(head) + " into " + nonfixRulesCut(base))
	}
	if code == 0 {
		return f[0], nil
	}
	files := slices.DeleteFunc(f[1:], func(p string) bool { return p == "" })
	if len(files) == 0 {
		return "", errors.New("git merge-tree named no file of the conflict with the base")
	}
	for _, p := range files {
		if !isList(p) {
			return "", errors.New("it conflicts with the base in " + nonfixRulesDropControls(p))
		}
	}
	return f[0], nil
}

// FixOrPort is minor_note's question of a story's text: whether its fix: or its port: is true as the
// judge reads each key (FMText's value, nonfixRulesValue's cut, then exactly true), so merge's note and
// the gate read the two keys by one rule. It decides nothing the gate decides.
func (d Deps) FixOrPort(txt string) bool {
	return nonfixRulesValue(d.Reads.FMText(txt, "fix")) == "true" || nonfixRulesValue(d.Reads.FMText(txt, "port")) == "true"
}

// nonfixRulesValue is a fix: or port: value as the gate trims it: cut at its first #, then its
// trailing blanks off, as stage_of takes them.
func nonfixRulesValue(v string) string {
	v, _, _ = strings.Cut(v, stageComment)
	return strings.TrimRight(v, asciiSpace)
}

// nonfixRulesDropControls is v with every ASCII control byte (0x00 to 0x1f, and 0x7f) left out, as
// ${v//[[:cntrl:]]/} leaves them out. Every other byte is kept as it is, one that is no part of a
// UTF-8 character too.
func nonfixRulesDropControls(v string) string {
	b := make([]byte, 0, len(v))
	for i := 0; i < len(v); i++ {
		if c := v[i]; c >= 0x20 && c != 0x7f {
			b = append(b, c)
		}
	}
	return string(b)
}

// nonfixRulesSubst is s as a command substitution captures it: its NUL bytes and trailing newlines
// off.
func nonfixRulesSubst(s string) string {
	return strings.TrimRight(strings.ReplaceAll(s, "\x00", ""), "\n")
}

// nonfixRulesCut is a SHA's first seven characters, as ${c:0:7} gives them.
func nonfixRulesCut(sha string) string {
	if len(sha) <= nonfixRulesShort {
		return sha
	}
	return sha[:nonfixRulesShort]
}
