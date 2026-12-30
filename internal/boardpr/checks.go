package boardpr

import (
	"errors"
	"io"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/epicguard"
	"github.com/redscaresu/swarm-dev/internal/fixmain"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/graph"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/merge"
	"github.com/redscaresu/swarm-dev/internal/pyjson"
	"github.com/redscaresu/swarm-dev/internal/review"
	"github.com/redscaresu/swarm-dev/internal/touchesrows"
)

// checksIndex is the throwaway index Changes builds, in the worktree's own git dir as
// git rev-parse --git-path names it, and checksIndexLock the lock git takes beside it.
const (
	checksIndex     = "swarm-board-index"
	checksIndexLock = ".lock"
	checksIndexEnv  = "GIT_INDEX_FILE="
)

// The name-status letters files reads: a copy's new path is its third field, a rename's both.
const (
	checksCopied  = "C"
	checksRenamed = "R"
)

// The board's folders and the files the checks read in them.
const (
	checksStories    = "stories/"
	checksEpics      = "epics/"
	checksHLDs       = "hld/"
	checksFixMain    = fixmain.Prefix + "*" + storyExt
	checksSwarm      = "/.swarm/"
	checksCritic     = "/split-critic.json"
	checksStatus     = "status"
	checksSplit      = "split"
	checksFindings   = "findings"
	checksFoldsIn    = "Folds in: "
	checksQuote      = `"`
	checksExtension  = "md"
	checksEpicKey    = "epic"
	checksBoardPaths = ", "
)

// checksReservedPrefixes start a slug that is another agent's name form, and checksReservedKinds says
// whose.
var (
	checksReservedPrefixes = []string{"conduct-", "review-"}
	checksReservedKinds    = map[string]string{"conduct-": "conductor", "review-": "review"}
)

// checksRetired matches a slug that ends as retire_agent's rename does (-done<N>), and
// checksRetiredFiles the files whose slug may.
var checksRetired = regexp.MustCompile(`-done[0-9]*$`)

const checksRetiredFiles = "*-done*" + storyExt

// ChecksIn is what Checks reads beside Deps: the board PR's name, the base branch open fetched to
// origin/<base>, the body file, and what the epic guard and the story repo check read from the frame
// (hld's Grants, the lead_epics setting and repos_dir).
type ChecksIn struct {
	Name      string
	Base      string
	BodyFile  string
	Grants    epicguard.Grants
	LeadEpics bool
	ReposDir  string
}

// Checks is board_pr open's checks, from the change list to the split critic,
// in bash's order and words, each refusal a Refusal: the changes since the base (Changes); a new
// fix-main story; a new slug that reads as another agent's name (checksReserved) or a retired one's
// (checksRetiredSlug); nothing changed; a story naming two repos; each path's quote check, then its board
// check; a decisions: block that does not read or names no **You:** step; an epic going active with no ticket; one going active above the stage the base allows; a
// plan writing over another plan's story; and a new split with no critic answer newer than the
// worktree. It gives the split folder, PROJECT_DIR/.swarm/<epic>, for a scope-<epic> PR that splits
// its epic, and "" for any other, and the changes.
func (d Deps) Checks(in ChecksIn) (split, changes string, err error) {
	wt := d.worktree(in.Name)
	if changes, err = d.Changes(wt, in.Base); err != nil {
		return "", "", err
	}
	if err := d.checksFixMain(wt, in.Base); err != nil {
		return "", "", err
	}
	if err := d.checksReserved(wt, in.Base); err != nil {
		return "", "", err
	}
	if err := d.checksRetiredSlug(wt, in.Base); err != nil {
		return "", "", err
	}
	files := checksFiles(changes)
	if files == "" {
		return "", "", Refusal{Text: "board-pr: " + wt + " changes nothing"}
	}
	if err := d.checksRepos(wt, files, in.ReposDir); err != nil {
		return "", "", err
	}
	if err := d.checksPaths(files); err != nil {
		return "", "", err
	}
	if err := d.checksDecisions(wt, files); err != nil {
		return "", "", err
	}
	r := epicguard.BoardPRReader{Repo: d.Repo, Store: d.Store, Worktree: wt, BaseBranch: in.Base, Changes: changes}
	if err := d.checksTicket(r, files, in); err != nil {
		return "", "", err
	}
	if err := d.checksStage(r, files, in.Grants); err != nil {
		return "", "", err
	}
	if err := d.checksTaken(r, wt, files, in); err != nil {
		return "", "", err
	}
	split, err = d.checksSplitDir(wt, in.Name, in.Base)
	return split, changes, err
}

// Changes is board_changes: git diff -M --name-status from the merge base of HEAD and origin/<base>
// to the worktree wt, its commits, uncommitted edits and new files alike, so a file moved with mv and
// not added pairs as a rename. It runs over a throwaway index, checksIndex in the worktree's git dir,
// holding the real index's entries (ls-files -s, a file force-added past .gitignore too) with each new
// file added as intent-to-add: the real index is left alone, and so is the object store but for
// git's empty blob, which add -N writes for its intent-to-add entries, as bash's did. --index-info
// records no stat data, so git compares every file by its bytes, and a file rewritten to the same size
// within the second it was checked out reads as changed. The index is removed before and after. A
// failing step refuses, carrying its stderr; a merge base that cannot be read is an empty argument to
// diff, as bash's $( ) handed it on, which diff then fails on.
func (d Deps) Changes(wt, base string) (string, error) {
	fail := func(stderr string) (string, error) {
		return "", Refusal{Text: "board-pr: cannot list the changes in " + wt, Stderr: stderr}
	}
	mb := d.git(d.LocalBound, wt, "merge-base", "HEAD", startFrom+base)
	_, _ = io.WriteString(d.Stderr, mb.Stderr)
	at := d.git(d.LocalBound, wt, "rev-parse", "--git-path", checksIndex)
	if at.Code != 0 {
		return fail(at.Stderr)
	}
	_, _ = io.WriteString(d.Stderr, at.Stderr)
	idx := strings.TrimRight(at.Stdout, "\n")
	if !strings.HasPrefix(idx, "/") {
		idx = wt + "/" + idx
	}
	if err := d.checksDrop(idx); err != nil {
		return fail("")
	}
	defer func() { _ = d.checksDrop(idx) }()
	entries := d.git(d.LocalBound, wt, "ls-files", "-s", "-z")
	if entries.Code != 0 {
		return fail(entries.Stderr)
	}
	_, _ = io.WriteString(d.Stderr, entries.Stderr)
	for _, step := range []struct {
		stdin string
		args  []string
	}{
		{entries.Stdout, []string{"update-index", "-z", "--index-info"}},
		{"", []string{"add", "-A", "-N", "."}},
	} {
		got, ok := d.checksIndexed(wt, idx, step.stdin, step.args...)
		if !ok {
			return fail(got.Stderr)
		}
		_, _ = io.WriteString(d.Stderr, got.Stderr)
	}
	diff, ok := d.checksIndexed(wt, idx, "", "-c", "core.quotepath=off", "diff", "--no-color", "-M", "--name-status",
		strings.TrimRight(mb.Stdout, "\n"))
	if !ok {
		return fail(diff.Stderr)
	}
	_, _ = io.WriteString(d.Stderr, diff.Stderr)
	return strings.TrimRight(diff.Stdout, "\n"), nil
}

// checksDrop removes the throwaway index and its lock, as bash's rm -rf of its temp folder did; one
// that is not there is no failure.
func (d Deps) checksDrop(idx string) error {
	for _, p := range []string{idx, idx + checksIndexLock} {
		if err := d.Store.Remove(p); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return nil
}

// checksIndexed runs git in wt over the throwaway index idx, under LocalBound, with stdin on its
// stdin, and reports whether it exited 0 within the bound.
func (d Deps) checksIndexed(wt, idx, stdin string, args ...string) (iface.GitResult, bool) {
	got, err := d.Repo.Run(iface.GitCall{Dir: wt, Bound: d.LocalBound, Args: args, Env: []string{checksIndexEnv + idx}, Stdin: stdin})
	return got, err == nil && !got.TimedOut && got.Code == 0
}

// checksFixMain refuses a <board>/stories/fix-main-*.md in the worktree that origin/<base> does not
// have, with fixmain's why line: the slug is swarm.sh's own, and git ignores such a file, so the
// change list would not show it. One the base tracks is left alone, and a name that does not stat (a
// dangling symlink) is skipped, as [[ -e ]] skipped it.
func (d Deps) checksFixMain(wt, base string) error {
	for _, slug := range d.checksNew(wt, base, checksStories, checksFixMain) {
		return Refusal{Text: "board-pr: " + fixmain.Why(slug)}
	}
	return nil
}

// checksReserved refuses a new story whose slug starts with conduct- or review-: its builder takes the
// slug as its agent name, and those are a conductor's (conduct-<epic>) and a review agent's
// (review-<slug>) name forms, which commands read as such. A story the base has is left alone.
func (d Deps) checksReserved(wt, base string) error {
	for _, prefix := range checksReservedPrefixes {
		for _, slug := range d.checksNew(wt, base, checksStories, prefix+"*"+storyExt) {
			return Refusal{Text: "board-pr: " + slug + " starts with " + prefix + ", which names a " + checksReservedKinds[prefix] +
				" agent, and its builder's agent name would clash with it; name the story " + strings.TrimPrefix(slug, prefix) + " or similar, without the prefix"}
		}
	}
	return nil
}

// checksRetiredSlug refuses a new story or epic whose slug ends in -done and any digits: its agents'
// names end with the slug, and swarm.sh renames a retired agent <name>-done<N> and tells one by that
// ending alone, so tidy would close them while they work. A slug the base has is left alone.
func (d Deps) checksRetiredSlug(wt, base string) error {
	for _, folder := range []string{checksStories, checksEpics} {
		for _, slug := range d.checksNew(wt, base, folder, checksRetiredFiles) {
			if checksRetired.MatchString(slug) {
				return Refusal{Text: "board-pr: " + folder + slug + storyExt + ": the slug ends in " + checksRetired.FindString(slug) +
					", as a retired agent's name does, so swarm.sh would close its live agents as retired; pick another slug, one that does not end in -done or -done<n>"}
			}
		}
	}
	return nil
}

// checksNew is the slug of each file in the board's folder of the worktree that matches pattern and
// that origin/<base> does not have. A name that does not stat (a dangling symlink) is skipped.
func (d Deps) checksNew(wt, base, folder, pattern string) []string {
	dir := d.BoardRel + folder
	found, err := d.Store.Glob(wt+"/"+dir, pattern)
	if err != nil {
		return nil
	}
	var slugs []string
	for _, f := range found {
		if _, err := d.Store.Stat(f); err != nil {
			continue
		}
		name := path.Base(f)
		if d.git(d.LocalBound, wt, "cat-file", "-e", startFrom+base+":"+dir+name).Code == 0 {
			continue
		}
		slugs = append(slugs, strings.TrimSuffix(name, storyExt))
	}
	return slugs
}

// checksFiles is each path changes names, one a line: a line's path, a copy's new path, and a
// rename's old path then its new one. It splits each line at its tabs as awk -F'\t' does, and drops
// the trailing empty lines, as $( ) did.
func checksFiles(changes string) string {
	var out []string
	for line := range strings.SplitSeq(changes, "\n") {
		f := strings.Split(line, "\t")
		if strings.HasPrefix(f[0], checksCopied) {
			out = append(out, checksField(f, 2))
		} else {
			out = append(out, checksField(f, 1))
		}
		if strings.HasPrefix(f[0], checksRenamed) {
			out = append(out, checksField(f, 2))
		}
	}
	return strings.TrimRight(strings.Join(out, "\n"), "\n")
}

// checksField is field i of f, or "" past its end, as awk gives a missing field.
func checksField(f []string, i int) string {
	if i < len(f) {
		return f[i]
	}
	return ""
}

// checksRepos refuses a story the PR adds or changes that names two repos or more: it would open a PR
// in each, and its review agent reviews one. A story is a regular .md file right in the board's
// stories folder, not its README, as bash's tests had it; each goes through review's repo check, and the
// refusal joins its lines with "; ".
func (d Deps) checksRepos(wt, files, reposDir string) error {
	project := path.Base(d.Project)
	var lines []string
	for f := range strings.SplitSeq(files, "\n") {
		dir, name := checksCut(f)
		if dir+"/" != d.BoardRel+checksStories || checksExt(f) != checksExtension || name == readme || !d.Store.IsFile(wt+"/"+f) {
			continue
		}
		data, err := d.Store.ReadFile(wt + "/" + f)
		if err != nil {
			return Refusal{Text: "board-pr: cannot read " + wt + "/" + f + ": " + err.Error()}
		}
		fm := touchesrows.FrontText(string(data))
		repos := review.Repos(fm, touchesrows.Entries(d.Store, fm, d.Project, reposDir), project)
		if l := review.SpanLine(strings.TrimSuffix(name, storyExt), repos); l != "" {
			lines = append(lines, l)
		}
	}
	if len(lines) == 0 {
		return nil
	}
	return Refusal{Text: "board-pr: " + strings.Join(lines, "; ")}
}

// checksDecisions refuses a story, epic or HLD the PR adds or changes whose decisions: block does not
// read (frontmatter.Decisions) or names a step that is none of its **You:** steps
// (frontmatter.YouSteps): next would never find that answer, and the user's stop would stay. An item is
// a regular .md file right in the board's stories, epics or hld folder, not its README. It skips one it
// cannot read: the repos check before it has refused such a story, and the ticket check after it
// refuses such an epic, each in its own words.
func (d Deps) checksDecisions(wt, files string) error {
	for f := range strings.SplitSeq(files, "\n") {
		dir, name := checksCut(f)
		folders := []string{d.BoardRel + checksStories, d.BoardRel + checksEpics, d.BoardRel + checksHLDs}
		if !slices.Contains(folders, dir+"/") || checksExt(f) != checksExtension || name == readme || !d.Store.IsFile(wt+"/"+f) {
			continue
		}
		data, err := d.Store.ReadFile(wt + "/" + f)
		if err != nil {
			continue
		}
		ds, err := frontmatter.Decisions(data)
		if err != nil {
			return Refusal{Text: "board-pr: " + f + ": " + err.Error()}
		}
		if bad := frontmatter.DecisionsUnknown(ds, frontmatter.YouSteps(data)); bad != "" {
			return Refusal{Text: "board-pr: " + f + ": " + bad}
		}
	}
	return nil
}

// checksCut splits p at its last /, as ${p%/*} and ${p##*/} do: with no /, both are p.
func checksCut(p string) (dir, name string) {
	i := strings.LastIndexByte(p, '/')
	if i < 0 {
		return p, p
	}
	return p[:i], p[i+1:]
}

// checksExt is what follows p's last dot, or all of p with none, as ${p##*.} gives.
func checksExt(p string) string {
	return p[strings.LastIndexByte(p, '.')+1:]
}

// checksPaths takes each path in turn: a path git C-quoted (a ", \, tab or newline in its name) is
// refused, as it would slip past the prefix checks here and in the epic guard; then one outside the
// board is: under BoardRel for a board in a folder, on merge.OnBoard's board paths for one at the root.
func (d Deps) checksPaths(files string) error {
	where := d.BoardRel
	if where == "" {
		where = "the board's paths (" + strings.Join(d.BoardPaths, checksBoardPaths) + ")"
	}
	for f := range strings.SplitSeq(files, "\n") {
		if strings.HasPrefix(f, checksQuote) {
			return Refusal{Text: "board-pr: " + f + " has a quote, backslash, tab or newline in its name; rename it"}
		}
		if !d.checksOnBoard(f) {
			return Refusal{Text: "board-pr: " + f + " is outside " + where}
		}
	}
	return nil
}

// checksOnBoard is in_board: f, from the repo root, is under the board's folder, or, for a board at
// the root, on its own paths.
func (d Deps) checksOnBoard(f string) bool {
	if d.BoardRel != "" {
		return strings.HasPrefix(f, d.BoardRel)
	}
	return merge.OnBoard(f, d.BoardPaths)
}

// checksTicket refuses the first epic among files that goes active with no ticket (epicguard's
// Ticket over the board PR's reader), naming after it the deleted epic whose agreed: it carries, when
// one does. A read that fails refuses with its text.
func (d Deps) checksTicket(r epicguard.BoardPRReader, files string, in ChecksIn) error {
	t := epicguard.Ticket{Reader: r, Grants: in.Grants, BoardRel: d.BoardRel, LeadEpics: in.LeadEpics}
	lines, err := t.Unticketed(strings.Split(files, "\n"), nil)
	if err != nil {
		return Refusal{Text: "board-pr: " + strings.TrimRight(err.Error(), "\n")}
	}
	first, _, _ := strings.Cut(strings.TrimRight(strings.Join(lines, "\n"), "\n"), "\n")
	if first == "" {
		return nil
	}
	slug, why, _ := strings.Cut(first, "\t")
	return Refusal{Text: "board-pr: " + slug + " goes active with no ticket (agreed: within the last " +
		strconv.Itoa(epicguard.AgreedMaxAge) + " days, parent:, hld: of an agreed HLD granting epics, or lead_epics = on)" +
		why + "; commit it as status: draft first, then run /swarm-dev:epic " + slug}
}

// checksStage refuses the first epic among files that goes active above the stage the base allows,
// whatever lead_epics says (epicguard's StageGate, git in the project), with the gate's line. A read
// that fails refuses with its text.
func (d Deps) checksStage(r epicguard.BoardPRReader, files string, grants epicguard.Grants) error {
	g := epicguard.StageGate{
		Reader: r, Repo: d.Repo, ProjectDir: d.Project, BoardRel: d.BoardRel,
		HLDTicket: func(p string) (bool, error) { return epicguard.HLDTicket(r, grants, p) },
	}
	line, err := g.Check(files, "")
	if err != nil {
		return Refusal{Text: "board-pr: " + strings.TrimRight(err.Error(), "\n")}
	}
	if line = strings.TrimRight(line, "\n"); line != "" {
		return Refusal{Text: "board-pr: " + line}
	}
	return nil
}

// checksTaken is story_taken for a plan PR: the first <board>/stories/<slug>.md among files (README.md
// excepted) that the base has with an epic: other than the plan's own, or none, is refused, unless the
// body file has a line "Folds in: <slug>", alone or then a space. The plan's own epic is the scope-
// PR's name past scope- (none for a plan-<hld>), and an epic: matches it as it is or made clean. Any
// other kind of board PR writes over what it likes. A base read that fails refuses.
func (d Deps) checksTaken(r epicguard.BoardPRReader, wt, files string, in ChecksIn) error {
	board := wt
	if d.BoardRel != "" {
		board += "/" + strings.TrimSuffix(d.BoardRel, "/")
	}
	if Kind(d.Store, in.Name, board) != kindPlan {
		return nil
	}
	own := strings.TrimPrefix(in.Name, kindScopePrefix)
	if own == in.Name {
		own = ""
	}
	for p := range strings.SplitSeq(files, "\n") {
		s, ok := strings.CutPrefix(p, d.BoardRel+checksStories)
		if !ok || strings.Contains(s, "/") || len(s) <= len(storyExt) || !strings.HasSuffix(s, storyExt) || s == readme {
			continue
		}
		s = strings.TrimSuffix(s, storyExt)
		was, err := r.Base(p)
		if errors.Is(err, epicguard.ErrReaderAbsent) {
			continue
		}
		if err != nil {
			return Refusal{Text: "board-pr: cannot read " + p + " at the base"}
		}
		// $( ) drops a NUL, and get_fm reads the rest.
		v, _, _ := frontmatter.Reader{}.GetFMText([]byte(strings.ReplaceAll(string(was), "\x00", "")), checksEpicKey)
		e := strings.TrimRight(graph.SlugList(strings.TrimRight(string(v), "\n")), "\n")
		if own != "" && e != "" && (e == own || clean(e) == own) {
			continue
		}
		if d.checksFolds(in.BodyFile, s) {
			continue
		}
		what := "a story with no epic:"
		if e != "" {
			what = "epic " + e + "'s story"
		}
		ref, _ := r.Ref()
		return Refusal{Text: "board-pr: this plan changes " + s + ", " + what + " on " + ref +
			"; give the plan's story another slug, or, to fold " + s + " in on purpose, name it under the plan's contradictions and put the line \"" +
			checksFoldsIn + s + "\" in the body file"}
	}
	return nil
}

// checksFolds reports whether the body file has a line "Folds in: <slug>", alone or then a space. A
// body that cannot be read folds nothing in, as awk failing on it did.
func (d Deps) checksFolds(body, slug string) bool {
	data, err := d.Store.ReadFile(body)
	if err != nil {
		return false
	}
	want := checksFoldsIn + slug
	for line := range strings.SplitSeq(string(data), "\n") {
		if line == want || strings.HasPrefix(line, want+" ") {
			return true
		}
	}
	return false
}

// checksSplitDir is the split check. A scope-<epic> PR whose epic file reads status: split in the
// worktree and not in origin/<base>'s copy (a show that fails reads as not split) is a new split: its
// critic's answer, PROJECT_DIR/.swarm/<epic>/split-critic.json, must parse to an object whose
// findings is a list, and must be newer than the worktree's .git in whole seconds of mtime, as perl's
// stat read them; a .git that does not stat counts as older. It gives that .swarm/<epic> folder, or ""
// for no new split. The status is the first status: line anywhere in the file, as fm's sed read it:
// a worktree's epic is never under the main checkout's board, so it has no state file.
func (d Deps) checksSplitDir(wt, name, base string) (string, error) {
	if !kindIs(name, kindScopePrefix) {
		return "", nil
	}
	epic := strings.TrimPrefix(name, kindScopePrefix)
	rel := d.BoardRel + checksEpics + epic + storyExt
	f := wt + "/" + rel
	if !d.Store.IsFile(f) {
		return "", nil
	}
	now, err := d.Store.ReadFile(f)
	if err != nil || checksStatusOf(string(now)) != checksSplit {
		return "", nil
	}
	if checksStatusOf(d.git(d.LocalBound, wt, "show", startFrom+base+":"+rel).Stdout) == checksSplit {
		return "", nil
	}
	split := d.Project + checksSwarm + epic
	data, err := d.Store.ReadFile(split + checksCritic)
	if err != nil || !checksListed(data) {
		return "", Refusal{Text: "board-pr: " + epic + " is split, but .swarm/" + epic +
			"/split-critic.json holds no {findings:[...]}; start the split critic first"}
	}
	if !d.checksNewer(split+checksCritic, wt+"/.git") {
		return "", Refusal{Text: "board-pr: " + epic + " is split, but .swarm/" + epic +
			"/split-critic.json is older than this board PR's worktree (an earlier draft's); start the split critic again"}
	}
	return split, nil
}

// checksStatusOf is the value of text's first line that starts status:, its leading spaces gone and
// then its NULs, as bash's $( ) dropped them, or "" for none: status: spl<NUL>it reads as split.
func checksStatusOf(text string) string {
	for line := range strings.SplitSeq(text, "\n") {
		if v, ok := strings.CutPrefix(line, checksStatus+":"); ok {
			return strings.ReplaceAll(strings.TrimLeft(v, " "), "\x00", "")
		}
	}
	return ""
}

// checksListed reports whether data parses, as Python's json reads it, to an object whose findings is
// a list.
func checksListed(data []byte) bool {
	v, err := pyjson.Decode(data)
	if err != nil {
		return false
	}
	o, ok := v.(pyjson.Object)
	if !ok {
		return false
	}
	findings, _ := o.Get(checksFindings)
	_, ok = findings.([]any)
	return ok
}

// checksNewer reports whether critic's mtime is a later whole second than git's: false when critic
// does not stat, true when git does not. Both follow symlinks, as perl's stat does.
func (d Deps) checksNewer(critic, git string) bool {
	c, err := d.Store.Stat(critic)
	if err != nil {
		return false
	}
	g, err := d.Store.Stat(git)
	if err != nil {
		return true
	}
	return c.ModTime().Unix() > g.ModTime().Unix()
}
