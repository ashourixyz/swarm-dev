package guard

// lossrules.go is the guard's rules on commands that lose work (hooks/merge-guard.sh's guard,
// kill_check, check_git, main_drops, polls_checks, story_git and story_merge), registered as the
// lose-work rule, which fails open. env -S's separators and quotes are stop.go's stopSeparators and
// stopUnquote (the Python's SEPARATORS and UNQUOTE), and the subcommands that take a branch in are
// stackmerge.go's integrates (STORY_MERGES), so each set has one copy.

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

// lossrulesLoops are the loops that poll their condition (LOOPS); for and select open a loop too,
// closed by done.
var lossrulesLoops = map[string]bool{"while": true, "until": true}

// lossrulesMoves are the git subcommands that move or reset a checkout (MOVES).
var lossrulesMoves = map[string]bool{"checkout": true, "switch": true, "restore": true, "stash": true, "clean": true}

// lossrulesDrops are the git subcommands that, with reset --hard, can drop work in the main checkout
// (DROPS).
var lossrulesDrops = map[string]bool{"restore": true, "clean": true}

// lossrulesShown is how many paths a refusal names before "and N more" (SHOWN).
const lossrulesShown = 5

// lossrulesKillEnds are the endings of a token that may run a kill (KILL_ENDS): /bin/kill, pkill,
// env -Skill. Only a command with one goes to StopKill.
var lossrulesKillEnds = []string{"kill", "killall"}

func init() {
	register(Rule{Name: RulesLoseWork, Check: lossrulesCheck})
}

// lossrulesWalk is guard()'s walk over one call's commands: the call, the readers over its lookups,
// the folder the next command runs in ("" once a cd goes where the walk cannot tell) and the loops
// open around it, innermost last.
type lossrulesWalk struct {
	c     Call
	r     suiteReader
	d     string
	loops []string
}

// lossrulesCheck is guard(): an Unsafe on a command that can lose work, nil when the call passes, and
// any other error when the walk cannot tell, ErrGitBound among them. It parses the call's code,
// stripped, and reads every command Parse gives, empty ones too, in order: in an agent's session the
// story-branch rule, then unless StoriesOnly the kill rule, then the cd rule. Under StoriesOnly a cd
// only moves the folder and nothing more runs. Otherwise git goes to the git rules, and in an agent's
// session a gh pr checks that polls and a make test with no TESTS= are refused.
func lossrulesCheck(c Call) error {
	cmds, err := Parse(PyStrip(c.Code))
	if err != nil {
		return err
	}
	w := &lossrulesWalk{c: c, r: suiteReader{Env: c.Env, UserHome: c.UserHome, Store: c.Store}, d: c.Cwd}
	for _, cmd := range cmds {
		w.loops = lossrulesLoopsAfter(w.loops, cmd.Words)
		if err := w.command(cmd); err != nil {
			return err
		}
	}
	return nil
}

// command runs the rules on one command, in guard()'s order.
func (w *lossrulesWalk) command(cmd ShellCommand) error {
	args, isCd := lossrulesCdArgs(cmd)
	name := ""
	if len(args) > 0 {
		name = suiteBase(args[0])
	}
	if w.c.Agent {
		if err := w.storyGit(cmd.Words); err != nil {
			return err
		}
	}
	if !w.c.StoriesOnly {
		if err := w.kill(cmd.Words); err != nil {
			return err
		}
	}
	switch {
	case isCd:
		return w.cd(cmd.End, args)
	case w.c.StoriesOnly:
		return nil
	case name == "git":
		return w.git(w.d, args[1:])
	case w.c.Agent && lossrulesPolls(w.r, w.d, cmd.Words, w.looped()):
		return NewUnsafe("gh pr checks loop", "")
	case w.c.Agent && w.r.runs(w.d, cmd.Words):
		return NewUnsafe("make test with no TESTS", "")
	}
	return nil
}

// cd is the cd rule on a cd whose operator after it is end: a cd before ; is refused, with the call
// rewritten where CdRewrite can, unless StoriesOnly. Any other moves the folder.
func (w *lossrulesWalk) cd(end string, args []string) error {
	if end == ";" && !w.c.StoriesOnly {
		return NewUnsafe("cd before ;", CdRewrite(w.c.Code))
	}
	w.move(args)
	return nil
}

// move moves the folder to the cd's first word that is - or no option (~ with none); cd - goes where
// the walk cannot tell.
// ponytail: no subshell scoping, so a cd inside ( ) still moves the folder for the commands after it.
func (w *lossrulesWalk) move(args []string) {
	t := "~"
	if k := slices.IndexFunc(args[1:], func(a string) bool { return a == "-" || !strings.HasPrefix(a, "-") }); k >= 0 {
		t = args[1+k]
	}
	if t == "-" {
		w.d = ""
	} else {
		w.d = w.r.at(w.d, t)
	}
}

// lossrulesCdArgs is cmd read past its openers when it is a cd the shell runs where the walk is: none
// in $( ), which moves nothing outside it.
func lossrulesCdArgs(cmd ShellCommand) ([]string, bool) {
	args := cmd.Words[lossrulesPast(cmd.Words, suiteOpeners):]
	return args, len(args) > 0 && suiteBase(args[0]) == "cd" && !cmd.Nested
}

// lossrulesReached is each folder the call's cds move the walk to from its cwd, in order, as the walk
// reads them; none where the walk cannot tell, and none when the code does not parse. Run looks for the
// project in them when the cwd is in none.
func lossrulesReached(c Call) []string {
	cmds, err := Parse(PyStrip(c.Code))
	if err != nil {
		return nil
	}
	w := &lossrulesWalk{c: c, r: suiteReader{Env: c.Env, UserHome: c.UserHome, Store: c.Store}, d: c.Cwd}
	var reached []string
	for _, cmd := range cmds {
		if args, ok := lossrulesCdArgs(cmd); ok {
			if w.move(args); w.d != "" {
				reached = append(reached, w.d)
			}
		}
	}
	return reached
}

// looped reports whether a while or until loop is open around the command: a for, a select or a
// while read loop polls nothing.
func (w *lossrulesWalk) looped() bool {
	return slices.ContainsFunc(w.loops, func(l string) bool { return lossrulesLoops[l] })
}

// lossrulesLoopsAfter is loops with the ones words open added, innermost last, and the innermost
// dropped when words' command is done. A while or until among the words before the command opens
// one, and so does a command that is for or select; a while whose command is read opens a read loop,
// one pass per line read.
func lossrulesLoopsAfter(loops, words []string) []string {
	k := lossrulesPast(words, suiteLeads)
	inner := words[k:]
	var opens []string
	last := ""
	for _, w := range words[:k] {
		if lossrulesLoops[w] {
			opens = append(opens, w)
		}
		if !suiteAssignment.MatchString(w) {
			last = w
		}
	}
	if len(inner) > 0 && (inner[0] == "for" || inner[0] == "select") {
		opens = append(opens, inner[0])
	}
	if len(opens) > 0 && len(inner) > 0 && inner[0] == "read" && last == opens[len(opens)-1] {
		opens[len(opens)-1] = "read"
	}
	loops = append(loops, opens...)
	if len(inner) > 0 && inner[0] == "done" && len(loops) > 0 {
		loops = loops[:len(loops)-1]
	}
	return loops
}

// lossrulesPast is the index of words' first word that is no assignment and not in set.
func lossrulesPast(words []string, set map[string]bool) int {
	k := 0
	for k < len(words) && (suiteAssignment.MatchString(words[k]) || set[words[k]]) {
		k++
	}
	return k
}

// kill is kill_check: StopKill's refusal of words read past their assignments and suiteLeads, with
// the session's kind and this system's stop signal numbers, asked only when a token of a word, split
// at PySpace and env -S's separators with its quotes and backslashes dropped, ends in kill or killall.
func (w *lossrulesWalk) kill(words []string) error {
	if !lossrulesAsksKill(words) {
		return nil
	}
	if form, reason := StopKill(words[lossrulesPast(words, suiteLeads):], w.c.Agent, w.c.StopNumbers); form != "" {
		return NewUnsafe(form, reason)
	}
	return nil
}

// lossrulesAsksKill reports whether a token of words ends in one of lossrulesKillEnds.
func lossrulesAsksKill(words []string) bool {
	for _, word := range words {
		for _, t := range strings.FieldsFunc(stopSeparators.Replace(word), PySpace) {
			t = stopUnquote.Replace(t)
			if slices.ContainsFunc(lossrulesKillEnds, func(end string) bool { return strings.HasSuffix(t, end) }) {
				return true
			}
		}
	}
	return false
}

// lossrulesPolls is polls_checks: whether words, one command run from d, are a gh pr checks that
// polls, inside a while or until loop (looped) or with --watch, read past what unwrap reads past.
func lossrulesPolls(r suiteReader, d string, words []string, looped bool) bool {
	_, k := r.unwrap(d, words)
	gh := words[k:]
	if len(gh) == 0 || suiteBase(gh[0]) != "gh" {
		return false
	}
	if sub := GhWords(gh[1:]); len(sub) < 2 || sub[0] != "pr" || sub[1] != "checks" {
		return false
	}
	return looped || slices.ContainsFunc(gh, func(g string) bool { return strings.HasPrefix(g, "--watch") })
}

// git is check_git: git's words run from d. An agent's git that moves or resets the checkout is
// refused in the main checkout of the call's own repo; a reset --hard, restore or clean that drops
// work in a swarm project's main checkout is refused, naming what it drops; and a checkout over an
// uncommitted change is refused.
func (w *lossrulesWalk) git(d string, words []string) error {
	d, words, _ = w.r.gitArgs(d, words)
	if d == "" || len(words) == 0 {
		return nil
	}
	sub, rest := words[0], words[1:]
	hard := sub == "reset" && slices.Contains(rest, "--hard")
	reads := ReadsOnly(sub, rest)
	if w.c.Agent && !reads && (lossrulesMoves[sub] || hard) {
		if err := w.mainCheckout(d, sub); err != nil {
			return err
		}
	}
	if !reads && (lossrulesDrops[sub] || hard) {
		if err := w.drops(d, sub, rest, hard); err != nil {
			return err
		}
	}
	return w.checkout(d, sub, rest)
}

// mainCheckout refuses an agent's git sub run from d when d's checkout is the main checkout of the
// repo the call's cwd is in, or the Project's repo when the cwd is in no repo, as when Run found the
// project through a cd. git_dirs runs for d, then for the cwd, as the Python's tuple reads them.
func (w *lossrulesWalk) mainCheckout(d, sub string) error {
	here, _, err := checkoutGitDirs(w.c.Repo, w.c.Store, d)
	if err != nil {
		return err
	}
	_, ours, err := checkoutGitDirs(w.c.Repo, w.c.Store, w.c.Cwd)
	if err == nil && ours == "" && w.c.Project != "" {
		_, ours, err = checkoutGitDirs(w.c.Repo, w.c.Store, w.c.Project)
	}
	if err != nil || here == "" || ours == "" || here != ours {
		return err
	}
	return NewUnsafe("git "+sub+" in the main checkout", "")
}

// drops refuses git sub <rest> run from d when mainDrops names what it drops, the first
// lossrulesShown and how many more.
func (w *lossrulesWalk) drops(d, sub string, rest []string, hard bool) error {
	lost, err := w.mainDrops(d, sub, rest)
	if err != nil || len(lost) == 0 {
		return err
	}
	named := strings.Join(lost[:min(lossrulesShown, len(lost))], ", ")
	if more := len(lost) - lossrulesShown; more > 0 {
		named += fmt.Sprintf(" and %d more", more)
	}
	if hard {
		sub = "reset --hard"
	}
	return NewUnsafe("git "+sub+" would drop work in the main checkout", named)
}

// checkout refuses git checkout <rest> run from d when it overwrites an uncommitted change.
func (w *lossrulesWalk) checkout(d, sub string, rest []string) error {
	if sub != "checkout" {
		return nil
	}
	drops, err := checkoutDropsChanges(w.c.Repo, d, rest)
	if err != nil || !drops {
		return err
	}
	return NewUnsafe("git checkout over uncommitted changes", "")
}

// mainDrops is main_drops: the files git reset --hard, restore or clean <rest>, run from d, drops in
// a swarm project's main checkout, once each in the order found; none in a linked worktree, whose
// .git is a file, or in a checkout with no .claude/swarm/config.
func (w *lossrulesWalk) mainDrops(d, sub string, rest []string) ([]string, error) {
	top, _, err := checkoutGitDirs(w.c.Repo, w.c.Store, d)
	if err != nil || top == "" {
		return nil, err
	}
	if !w.c.Store.IsFile(checkoutJoin(top, ".claude/swarm/config")) || !checkoutIsDir(w.c.Store, checkoutJoin(top, ".git")) {
		return nil, nil
	}
	switch sub {
	case "reset":
		return w.resetDrops(d, top, rest)
	case "clean":
		out, err := checkoutGit(w.c.Repo, d, append([]string{"--no-optional-locks", "clean"}, DryRun(rest)...)...)
		var lost []string
		for _, line := range checkoutLines(out) {
			if path, ok := strings.CutPrefix(line, "Would remove "); ok {
				lost = append(lost, path)
			}
		}
		return lost, err
	}
	return w.restoreDrops(d, top, rest)
}

// resetDrops is reset --hard's drops: each tracked file with a change, then each untracked or ignored
// one in the way of a file the commit it resets to has (its first word that is no option, else HEAD).
func (w *lossrulesWalk) resetDrops(d, top string, rest []string) ([]string, error) {
	target := "HEAD"
	if k := slices.IndexFunc(rest, func(r string) bool { return !strings.HasPrefix(r, "-") }); k >= 0 {
		target = rest[k]
	}
	lines, err := checkoutStatus(w.c.Repo, d, nil)
	if err != nil {
		return nil, err
	}
	var lost []string
	for _, line := range lines {
		rs := []rune(line)
		lost = append(lost, string(rs[min(3, len(rs)):]))
	}
	displaced, err := checkoutDisplaced(w.c.Repo, w.c.Store, top, target, nil)
	if err != nil {
		return nil, err
	}
	return lossrulesOnce(append(lost, displaced...)), nil
}

// restoreDrops is restore's drops, when it writes the working tree: with --source, each untracked or
// ignored file in the way of a file the source has that its paths name (ls-files with --with-tree
// matches pathspecs as restore does), then each file with a change it overwrites. With
// --pathspec-from-file the paths are in a file, so a change anywhere in the checkout counts.
func (w *lossrulesWalk) restoreDrops(d, top string, rest []string) ([]string, error) {
	words := RestoreArgs(rest)
	paths := words.Paths
	if slices.ContainsFunc(rest, func(r string) bool { return strings.HasPrefix(r, "--pathspec-from-file") }) {
		paths = []string{":/"}
	}
	if !words.Worktree || len(paths) == 0 {
		return nil, nil
	}
	var extra []string
	if words.Source != "" {
		named, err := checkoutGit(w.c.Repo, d, append([]string{"ls-files", "--full-name", "-z", "--with-tree=" + words.Source, "--"}, paths...)...)
		if err != nil {
			return nil, err
		}
		if named != "" {
			keep := map[string]bool{}
			for p := range strings.SplitSeq(named, "\x00") {
				keep[p] = true
			}
			if extra, err = checkoutDisplaced(w.c.Repo, w.c.Store, top, words.Source, keep); err != nil {
				return nil, err
			}
		}
	}
	over, err := checkoutOverwrites(w.c.Repo, d, paths, words.Staged)
	if err != nil {
		return nil, err
	}
	return lossrulesOnce(append(over, extra...)), nil
}

// lossrulesOnce is paths with each one's later copies dropped, as dict.fromkeys keeps them.
func lossrulesOnce(paths []string) []string {
	seen := map[string]bool{}
	var once []string
	for _, p := range paths {
		if !seen[p] {
			seen[p] = true
			once = append(once, p)
		}
	}
	return once
}

// storyGit is story_git: storyMerge for words, one command run from d in an agent's session, when it
// is a git merge or pull, read past what unwrap reads past and git's own options. An Unsafe and
// ErrGitBound pass up; any other error lets this command through, and the walk goes on.
func (w *lossrulesWalk) storyGit(words []string) error {
	d, k := w.r.unwrap(w.d, words)
	if d == "" || k >= len(words) || suiteBase(words[k]) != "git" {
		return nil
	}
	at, rest, opts := w.r.gitArgs(d, words[k+1:])
	if at == "" || len(rest) == 0 || !integrates[rest[0]] {
		return nil
	}
	err := w.storyMerge(d, opts, at, rest)
	if _, refused := errors.AsType[*Unsafe](err); refused || errors.Is(err, ErrGitBound) {
		return err
	}
	return nil
}

// storyMerge is story_merge: an Unsafe when the agent's git <opts> <words>, run from d, merges another
// story's branch that StackRefusal's record does not name for the branch git <opts> is on. Only a call
// a word of which after the subcommand holds story/ is read. The project is the Board when it is an
// absolute folder, else the one the checkout git <opts> works in is in, through its main checkout,
// from at when git cannot say which.
func (w *lossrulesWalk) storyMerge(d string, opts []string, at string, words []string) error {
	if !slices.ContainsFunc(words[1:], func(word string) bool { return strings.Contains(word, storyPrefix) }) {
		return nil
	}
	project := w.c.Board
	if !strings.HasPrefix(project, "/") || !checkoutIsDir(w.c.Store, project) {
		var err error
		if project, err = w.storyProject(d, opts, at); err != nil || project == "" {
			return err
		}
	}
	branch, err := checkoutGit(w.c.Repo, d, append(slices.Clone(opts), "symbolic-ref", "--quiet", "--short", "HEAD")...)
	if err != nil {
		return err
	}
	refusal, err := w.c.StackRefusal(project, PyStrip(branch), words)
	if err != nil || refusal == "" {
		return err
	}
	return NewUnsafe("merge of another story's branch", refusal)
}

// storyProject is the swarm project the checkout git <opts>, run from d, works in is in, as its main
// checkout has it: from git's top, or from at when git gives none; "" outside every project.
func (w *lossrulesWalk) storyProject(d string, opts []string, at string) (string, error) {
	top, err := checkoutGit(w.c.Repo, d, append(slices.Clone(opts), "rev-parse", "--show-toplevel")...)
	if err != nil {
		return "", err
	}
	if top = PyStrip(top); top == "" {
		top = at
	}
	project, err := checkoutProject(w.c.Repo, w.c.Store, top)
	if err != nil || project == "" {
		return "", err
	}
	main, err := checkoutMainCheckout(w.c.Repo, w.c.Store, project)
	if err != nil || main == "" {
		return project, err
	}
	return main, nil
}
