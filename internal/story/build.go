package story

// This file is build_story (bin/lib/build.sh:320-424 at 5038f55a): a story's checks, its worktree and
// its brief, in bash's order, then startloop.go's starts. The story entry (cmd/swarm/story.go) runs it,
// filling BuildDeps from the packages each step names.
//
// The order is the contract. Nothing is made before the old build is cleared, and the clash record,
// the open parents and the worktree can still refuse after that, leaving the old build gone and
// nothing started, as the bash did.

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/stack"
	"github.com/redscaresu/swarm-dev/internal/touchesrows"
)

// The paths Build reads and writes, from the board's and the project's folders.
const (
	buildStories = "/stories/"
	buildMD      = ".md"
	buildBriefs  = "/.swarm/briefs/"
	buildGoalMD  = ".goal.md"
	buildTextSHA = ".story.sha"
	buildBranch  = "story/"
)

// The front-matter keys Build reads, the values it compares them with and the state keys it writes.
const (
	buildKeyStatus    = "status"
	buildKeyKind      = "kind"
	buildKeyRepo      = "repo"
	buildKeyHeldBy    = "held_by"
	buildKeyEpic      = "epic"
	buildKeyStackedOn = "stacked_on"
	buildKeyPRs       = "prs"
	buildReady        = "ready"
	buildBlocked      = "blocked"
	buildKindDocs     = "docs"
	buildKindChore    = "chore"
	buildKindLead     = "lead"
	buildKindOperator = "operator"
)

// buildDie starts a nested die's line on stderr, which Build says for a read bash's $( ) died in.
const buildDie = "swarm: "

// The events.tsv commands Build records: a retried try's story line, a stacked retry's stacked line and
// an escalate build's line.
const (
	buildEventStory    = "story"
	buildEventStacked  = "stacked"
	buildEventEscalate = "escalate"
)

// Exit is a stop that is no die: the command exits with Code, its words already said on stderr, as
// set -e or an `|| exit` ended the bash.
type Exit struct{ Code int }

func (e *Exit) Error() string { return "exit " + strconv.Itoa(e.Code) }

// BuildDeps is what Build reads and runs through. FM reads the board (its Board is BOARD) and its Store
// writes the brief under its ProjectDir's .swarm/briefs/. Starts is STARTS_PER_REVIEW. Out and Err are
// bash's stdout and stderr.
//
// Each func is a step another package holds, named for the bash it stands in for and asked of the slug
// Build is given. An error one gives is its die line without "swarm: ", or an *Exit for one that said
// its words itself, and Build returns it as it is.
type BuildDeps struct {
	FM       frontmatter.Reader
	Starts   int
	Out, Err io.Writer

	// FixMainWrote is fix_main_wrote, and FixMainWhy fix_main_slug_why's line, "" for a slug a planner
	// may take.
	FixMainWrote func() bool
	FixMainWhy   func() string
	// LeadHold is under_lead_hold: the why of the lead's hold and whether there is one, or the die of
	// a hold that cannot be read.
	LeadHold func() (why string, held bool, err error)
	// LoadHold is load_hold, which runs nothing with max_load off.
	LoadHold func() error
	// ClashParent is clash_parent: the one story stack_on_clash starts this one on; any error is none.
	ClashParent func() (string, error)
	// Overlap is touches_overlap (touchesrows.OverlapCheck).
	Overlap func(touchesrows.OverlapStart) touchesrows.OverlapResult
	// Role is story_role and Env story_env, each erring with its line. Policy is `policy <role>`.
	Role   func() (string, error)
	Env    func() (string, error)
	Policy func(role string) error
	// Logins refuses the start while a login the builder needs has expired or is missing, its env: names
	// saying which tokens reach it. One it could not check refuses nothing.
	Logins func(names string) error
	// RepoDir is repo_dir, its error the line Build names the slug before. Trusted is require_trusted.
	RepoDir func(repo string) (string, error)
	Trusted func(src string) error
	// Goal is goal_preflight: the story's goal condition, "" with goal off.
	Goal func(src string) (string, error)
	// Base is base_for, which fetches, and Unpushed story_unpushed, which needs that fetch.
	Base     func(src string) (string, error)
	Unpushed func(src, base string) error
	// WorktreeFor is worktree_for. BuildExists is build_exists, and StartedElsewhere is true when origin
	// has story/<slug> and src has neither its worktree nor its local branch.
	WorktreeFor      func(src string) string
	BuildExists      func(src string) bool
	StartedElsewhere func(src string) bool
	// OldBuild is old_build_hold's phrase, "" when nothing keeps the old build. ClearOld is
	// clear_old_build: the line saying what it removed, or its die.
	OldBuild func(src, base string) string
	ClearOld func(src string) (string, error)
	// SetState is state_set of the story with key and value pairs.
	SetState func(pairs ...string) error
	// OpenParents is open_parents: the story's open depends_on slugs, space-separated.
	OpenParents func() (string, error)
	// Stack is stack_start's made part (stack.Deps.Start). StackAllow is `_stack-allow set <slug>
	// <branches>`, its error's text what that run printed, die line and all.
	Stack      func(src, wt string, parents []string) (stack.Started, error)
	StackAllow func(branches []string) error
	// WorktreeAdd is `git -C <src> worktree add -q -b story/<slug> <wt> origin/<base>`.
	WorktreeAdd func(src, wt, base string) error
	// Brief is story_brief: the brief's text, and what it said on stderr meanwhile.
	Brief func(src, base string) (text, warn string)

	// The start loop's steps are in startloop.go's StartLoopDeps.
	StartLoopDeps
	// SendGoal is send_goal <slug> <goal file> brief <since>, since in whole seconds.
	SendGoal func(goalFile string, since int64) error
}

// buildRun is one Build as it goes: the story, what each step read, and what the start needs.
type buildRun struct {
	d                        BuildDeps
	slug, story              string
	strict, reused           bool
	clash, role, names, goal string
	src, base, wt, prompt    string
	parents                  []string
	stacked                  stack.Started
	since                    int64
}

// Build is build_story <slug> [strict]: it starts the builder of a ready story in its own worktree,
// with its brief, or refuses, its error the die line without "swarm: " or an *Exit. Its steps run in
// the bash's order:
//
//  1. The story file is there. With strict, a fix-main- slug fix_main did not write is refused.
//  2. Its status is ready, and the lead holds no hold on it.
//  3. Its kind is code (none is code), docs or chore.
//  4. With strict, the load hold.
//  5. The clash parent, a failure read as none, then the overlap check, which skips it.
//  6. The role, the env names and the policy, then the logins an agent needs, which those names decide.
//  7. The repo's folder, its trust and the goal's preflight.
//  8. The base, which fetches, then the unpushed check.
//  9. An old build: refused when, with strict, it started elsewhere, when held_by: keeps it, or when
//     OldBuild names what keeps it; else it is cleared, and the start is a reused slug's.
//  10. The clash recorded as stacked_on, then the open parents, a failed read refused.
//  11. The worktree: the stacked start on the parents, or from origin/<base> with an empty stack record.
//  12. The hash of the story's text, the brief, and the goal file.
//  13. The starts (startloop.go).
//  14. An escalate build's event, then the goal.
func Build(d BuildDeps, slug string, strict bool) error {
	b := &buildRun{d: d, slug: slug, strict: strict, story: d.FM.Board + buildStories + slug + buildMD}
	for _, step := range []func() error{b.file, b.status, b.kind, b.load, b.overlap, b.roles, b.logins, b.repo, b.fetch,
		b.oldBuild, b.parentsRead, b.worktree, b.brief, b.startLoop, b.after} {
		if err := step(); err != nil {
			return err
		}
	}
	return nil
}

// file is step 1.
func (b *buildRun) file() error {
	if !b.d.FM.Store.IsFile(b.story) {
		return errors.New("no story " + b.story)
	}
	if b.strict && !b.d.FixMainWrote() {
		if why := b.d.FixMainWhy(); why != "" {
			return errors.New(why)
		}
	}
	return nil
}

// status is step 2. A status that cannot be read is not ready, as bash's [[ "$(fm ...)" ]] read it,
// after the read's error on stderr, as fm's die in that $( ) said it.
func (b *buildRun) status() error {
	st, err := roleValue(b.d.FM.FM, b.story, buildKeyStatus)
	if err != nil {
		b.say(buildDie + err.Error() + "\n")
	}
	if st != buildReady {
		return errors.New(b.slug + " is not status: ready")
	}
	why, held, err := b.d.LeadHold()
	if err != nil {
		return err
	}
	if held {
		return errors.New(b.slug + " is held by the lead (" + why + "): start it only after swarm.sh hold --release " + b.slug +
			"; nothing was started")
	}
	return nil
}

// kind is step 3.
func (b *buildRun) kind() error {
	kind, err := b.fm(buildKeyKind)
	if err != nil {
		return err
	}
	switch kind {
	case "", RoleCode, buildKindDocs, buildKindChore:
		return nil
	case buildKindLead:
		return errors.New(b.slug + " is kind: lead — real cloud, credentials or a human step; the lead runs it, not a swarm agent")
	case buildKindOperator:
		return errors.New(b.slug + " is kind: operator, which is now kind: lead: change it, and mark the user's step **You:**")
	}
	return errors.New(b.slug + " has kind: " + kind + "; an agent builds only code, docs or chore")
}

// load is step 4.
func (b *buildRun) load() error {
	if !b.strict {
		return nil
	}
	return b.d.LoadHold()
}

// overlap is step 5: each warning goes to stderr, and a refusal stops the start.
func (b *buildRun) overlap() error {
	clash, err := b.d.ClashParent()
	if err == nil {
		b.clash = clash
	}
	r := b.d.Overlap(touchesrows.OverlapStart{Slug: b.slug, Skip: b.clash, Strict: b.strict})
	for _, w := range r.Warnings {
		b.say(w + "\n")
	}
	if r.Refusal != "" {
		return errors.New(r.Refusal)
	}
	return nil
}

// roles is step 6.
func (b *buildRun) roles() error {
	var err error
	if b.role, err = b.d.Role(); err != nil {
		return err
	}
	if b.names, err = b.d.Env(); err != nil {
		return err
	}
	return b.d.Policy(b.role)
}

// logins is the end of step 6: before the fetch, which needs gh's login too, and before anything is made.
func (b *buildRun) logins() error { return b.d.Logins(b.names) }

// repo is step 7. repo: is the first line anywhere in the story, as bash's sed read it: no state file
// holds it, as it is no SET_FM_KEYS key.
func (b *buildRun) repo() error {
	repo, err := b.fm(buildKeyRepo)
	if err != nil {
		return err
	}
	if b.src, err = b.d.RepoDir(repo); err != nil {
		return errors.New(b.slug + ": " + err.Error())
	}
	if err := b.d.Trusted(b.src); err != nil {
		return err
	}
	b.goal, err = b.d.Goal(b.src)
	return err
}

// fetch is step 8.
func (b *buildRun) fetch() error {
	var err error
	if b.base, err = b.d.Base(b.src); err != nil {
		return err
	}
	return b.d.Unpushed(b.src, b.base)
}

// oldBuild is step 9. held_by: that cannot be read holds nothing, as bash's [[ -z "$(get_fm ...)" ]].
func (b *buildRun) oldBuild() error {
	branch := buildBranch + b.slug
	b.wt = b.d.WorktreeFor(b.src)
	if !b.d.BuildExists(b.src) {
		return nil
	}
	if b.strict && b.d.StartedElsewhere(b.src) {
		return errors.New(b.slug + ": started elsewhere: origin/" + branch + " has no worktree here, so nothing was started: the lead re-adopts that build, or, once no open PR is on " +
			branch + ", runs swarm.sh story " + b.slug + " to build it afresh")
	}
	if held, _ := roleValue(b.d.FM.GetFM, b.story, buildKeyHeldBy); held != "" {
		return errors.New(b.slug + " was held until its parents merged, and its build is kept in " + b.wt +
			": never start it again. Act on the Stacked line swarm.sh status prints for " + b.slug + ", then review it again and run swarm.sh review " +
			b.slug + " <PR URL>")
	}
	if why := b.d.OldBuild(b.src, b.base); why != "" {
		return errors.New(b.slug + " has a build already (" + branch + " or " + b.wt + " exists in " + b.src + "), and " + why +
			": it has started, so wait on its builder, and to build it again from scratch remove that worktree and branch first")
	}
	line, err := b.d.ClearOld(b.src)
	if err != nil {
		return err
	}
	_, _ = io.WriteString(b.d.Out, line+"\n")
	b.reused = true
	return nil
}

// parentsRead is step 10.
func (b *buildRun) parentsRead() error {
	if b.clash != "" {
		if err := b.d.SetState(buildKeyStackedOn, b.clash); err != nil {
			return err
		}
	}
	parents, err := b.d.OpenParents()
	if err != nil {
		return errors.New(b.slug + ": its depends_on could not be read, so whether it starts on a parent's branch is not known; nothing was started")
	}
	b.parents = strings.Fields(parents)
	return nil
}

// worktree is step 11. A stacked start refused with Blocked sets the story back to blocked first. Either
// arm then writes the stack record, and a write that fails warns and starts all the same.
func (b *buildRun) worktree() error {
	if len(b.parents) == 0 {
		if err := b.d.WorktreeAdd(b.src, b.wt, b.base); err != nil {
			return err
		}
		if err := b.d.StackAllow(nil); err != nil {
			b.say(b.slug + ": could not empty .swarm/stack/" + b.slug + " (" + buildLastLine(err) + "), so the guard lets its builder merge another story's branch\n")
		}
		return nil
	}
	var err error
	if b.stacked, err = b.d.Stack(b.src, b.wt, b.parents); err != nil {
		var r stack.Refusal
		if errors.As(err, &r) && r.Blocked {
			if err := b.d.SetState(buildKeyStatus, buildBlocked, buildKeyPRs, ""); err != nil {
				return err
			}
		}
		return err
	}
	if err := b.d.StackAllow(b.stacked.Branches); err != nil {
		b.say(b.slug + ": could not record " + strings.Join(b.stacked.Merged, " ") + " in .swarm/stack/" + b.slug + " (" + buildLastLine(err) +
			"), so the guard refuses a merge of their branches that its Stacked line names\n")
	}
	return nil
}

// BuildTextFile is the file a build of slug records its story's BuildTextSum in, which review-agent reads.
func BuildTextFile(projectDir, slug string) string {
	return projectDir + buildBriefs + slug + buildTextSHA
}

// BuildTextSum is the sha256, in hex, of a story's text below its front matter: past the second line that
// is exactly ---, or all of it with no second. The front matter stays out, as a conductor adds to touches:
// while a build runs.
func BuildTextSum(text []byte) string {
	body, delimiters := text, 0
	for rest := text; len(rest) > 0 && delimiters < 2; {
		var line []byte
		if line, rest, _ = bytes.Cut(rest, []byte("\n")); string(line) == "---" {
			delimiters++
		}
		if delimiters == 2 {
			body = rest
		}
	}
	sum := sha256.Sum256(body)
	return hex.EncodeToString(sum[:])
}

// brief is step 12: an earlier build's goal file goes first, then the hash of the story's text
// (BuildTextFile), read before the brief is made of it. The brief is then written whole: the story's
// brief, the stacked lines, the reused slug's line and the clash's line; then this build's goal file.
func (b *buildRun) brief() error {
	st := b.d.FM.Store
	dir := b.d.FM.ProjectDir + buildBriefs
	b.prompt = dir + b.slug + buildMD
	goal := b.goalFile()
	if err := st.MkdirAll(dir); err != nil {
		return errors.New("cannot make " + dir + ": " + err.Error())
	}
	if err := st.Remove(goal); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return errors.New("cannot remove " + goal + ": " + err.Error())
	}
	story, err := st.ReadFile(b.story)
	if err != nil {
		return errors.New("cannot read " + b.story + ": " + err.Error())
	}
	sum := BuildTextFile(b.d.FM.ProjectDir, b.slug)
	if err := st.WriteFile(sum, []byte(BuildTextSum(story)+"\n")); err != nil {
		return errors.New("cannot write " + sum + ": " + err.Error())
	}
	text, warn := b.d.Brief(b.src, b.base)
	b.say(warn)
	if err := st.WriteFile(b.prompt, []byte(text+b.briefLines())); err != nil {
		return errors.New("cannot write " + b.prompt + ": " + err.Error())
	}
	if b.goal == "" {
		return nil
	}
	if err := st.WriteFile(goal, []byte(b.goal+"\n")); err != nil {
		return errors.New("cannot write " + goal + ": " + err.Error())
	}
	return nil
}

// briefLines is what goes after the story's brief: stack_brief's lines, then the lines for a reused slug
// and for a clash, each ending in a LF.
func (b *buildRun) briefLines() string {
	var s strings.Builder
	if len(b.parents) > 0 {
		s.WriteString(b.stacked.Brief(b.base))
	}
	branch := buildBranch + b.slug
	if b.reused {
		s.WriteString("This slug was built before, and origin may still have that build's " + branch +
			", with no open PR: if a plain push of your branch is refused as not a fast-forward, push with `git push --force-with-lease origin " +
			branch + "`, which replaces it.\n")
	}
	if b.clash != "" {
		s.WriteString(b.clash + " is no depends_on of this story: its touches clash with yours, and stack_on_clash = on started you on its branch in place of waiting for its merge.\n")
	}
	return s.String()
}

// after is step 14: an escalate build's event, its attempt one more than attempts: (which story_role has
// checked is a whole number; one that cannot be read is 0), then the goal, timed from the last try.
func (b *buildRun) after() error {
	if b.role == RoleEscalate {
		attempts, _ := roleValue(b.d.FM.GetFM, b.story, roleKeyAttempts)
		n, _ := strconv.Atoi(attempts)
		b.d.Event(buildEventEscalate, "ok (attempt "+strconv.Itoa(n+1)+")")
	}
	if b.goal == "" {
		return nil
	}
	return b.d.SendGoal(b.goalFile(), b.since)
}

// goalFile is the brief's goal file, beside it.
func (b *buildRun) goalFile() string {
	return b.d.FM.ProjectDir + buildBriefs + b.slug + buildGoalMD
}

// fm is the story's key as fm read it, a read that fails dying as bash's set -e ended it.
func (b *buildRun) fm(key string) (string, error) {
	v, err := roleValue(b.d.FM.FM, b.story, key)
	if err != nil {
		return "", errors.New(b.story + ": cannot read it: " + err.Error())
	}
	return v, nil
}

// say writes s on stderr, as is; a stderr that fails to take it cannot be told so.
func (b *buildRun) say(s string) {
	if s != "" {
		_, _ = io.WriteString(b.d.Err, s)
	}
}

// buildLastLine is the last line of err's text, its trailing newlines dropped, as bash's
// ${why##*$'\n'} cut a $( ) run's output.
func buildLastLine(err error) string {
	s := strings.TrimRight(err.Error(), "\n")
	return s[strings.LastIndex(s, "\n")+1:]
}
