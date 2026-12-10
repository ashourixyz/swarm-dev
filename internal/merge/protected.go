package merge

// The paths only the user changes, whether a PR's repo is this plugin's own, and which of those paths
// the merge_protected setting lifts: the one copy of each list and rule. bash asks them through the
// binary's _reader forms (cmd/swarm/reader_protected.go): bin/lib/board.sh's protected_paths, own_repo
// and protected_unlifted, and bin/lib/merge.sh's own_unknown. PRHLD (prhld.go) calls them too.

import (
	"slices"
	"strings"
	"unicode/utf8"
)

// OwnState is whether a PR's repo is this plugin's own repo, as own_repo's exit status says it. The
// zero value is OwnUnknown, so a state nobody set fails closed.
type OwnState int

const (
	// OwnUnknown: plugin_repo could not answer (own_repo's exit 2). Protected counts it as Own.
	OwnUnknown OwnState = iota
	// Own: the repo is this plugin's own repo (own_repo's exit 0).
	Own
	// NotOwn: plugin_repo answered and named another repo (own_repo's exit 1).
	NotOwn
)

// protectedEveryRepo are the directories only the user changes in every repo, each with its trailing
// slash: what checks a merge or what the agents may do.
var protectedEveryRepo = []string{".claude/", ".github/", "hooks/"}

// protectedMakefiles are the root files only the user changes in every repo: the Makefile, under each
// name make reads. A file of that name below the root is none of them.
var protectedMakefiles = []string{"GNUmakefile", "makefile", "Makefile"}

// protectedOwn is the directories only the user changes in this plugin's own repo, on top of every
// repo's. They are the four Go packages that hold its guard, merge, release and agent-start rules, its
// plugin manifests, and internal/layers/, whose checks keep those rules inside the four: a PR that
// could change it unheld could move a rule out of them and widen a check's short list in one diff. internal/iface/ is not here, since every port adds methods to it. Each is a whole
// directory with its trailing slash, so internal/guardian/ and internal/layersx/ are none of them.
var protectedOwn = []string{
	"internal/guard/", "internal/merge/", "internal/release/", "internal/agentenv/", "internal/layers/",
	".claude-plugin/",
}

// protectedOwnCode is the directories of protectedOwn that merge_protected = code merges unheld
// (Unlifted), every one but .claude-plugin/, which the release reads. It is written out, not derived,
// so a directory added to protectedOwn and not here stays held under code: the two lists can only
// drift towards a hold.
var protectedOwnCode = []string{
	"internal/guard/", "internal/merge/", "internal/release/", "internal/agentenv/", "internal/layers/",
}

// OwnList is a copy of the own-repo directories (protectedOwn), in their order, so a caller cannot
// change the list the checks read.
func OwnList() []string {
	return slices.Clone(protectedOwn)
}

// OwnRepo is own_repo's answer for repo, an owner/repo, given plugin_repo's: pluginRepo, with ok false
// when plugin_repo could not answer. It compares the two in any case of letters (strings.EqualFold),
// as own_repo compares them in lower case, since a PR URL keeps the case it was written in. So a
// caller that passes plugin_repo's answer in another case still gets Own. An empty pluginRepo is
// OwnUnknown even with ok, as plugin_repo never answers with nothing.
func OwnRepo(repo, pluginRepo string, ok bool) OwnState {
	if !ok || pluginRepo == "" {
		return OwnUnknown
	}
	if strings.EqualFold(repo, pluginRepo) {
		return Own
	}
	return NotOwn
}

// Protected is protected_paths' answer: the paths, in the order given and with any repeats, that only
// the user changes in a repo whose state is own. Those are the paths under protectedEveryRepo and the
// root protectedMakefiles in every repo, and the paths under the own-repo directories (OwnDir) unless
// own is NotOwn. So OwnUnknown, and any other value, counts as Own: it fails closed. With anyCase it
// matches in any case of letters (protectedPrefix), as protected_hold does, since a case-insensitive
// checkout (macOS's default) reads Hooks/x.sh as hooks/x.sh. With none it returns nil.
func Protected(paths []string, own OwnState, anyCase bool) []string {
	var out []string
	for _, p := range paths {
		if protectedAnyRepo(p, anyCase) || own != NotOwn && OwnDir(p, anyCase) {
			out = append(out, p)
		}
	}
	return out
}

// OwnDir reports whether path is under one of the own-repo directories (protectedOwn): own_unknown's
// question, which it asks with anyCase.
func OwnDir(path string, anyCase bool) bool {
	return protectedUnder(path, protectedOwn, anyCase)
}

// CodeDir reports whether path is under one of the directories merge_protected = code merges unheld
// (protectedOwnCode): the question protected_unlifted's code filter asks, with anyCase.
func CodeDir(path string, anyCase bool) bool {
	return protectedUnder(path, protectedOwnCode, anyCase)
}

// The merge_protected values that lift a protected path: on lifts every one, code those under CodeDir.
const (
	protectedLiftAll  = "on"
	protectedLiftCode = "code"
)

// Unlifted is protected_unlifted: the protected paths, in the order given, that the merge_protected
// value setting does not lift. on lifts every one, so it returns nil; code lifts those under CodeDir,
// in any case of letters; any other value, off or one nobody set, lifts none. PRHLD and the merge
// hold both filter through it, so under merge = human an HLD merge grant covers a protected path
// exactly when merge = agent's hold lifts it.
func Unlifted(paths []string, setting string) []string {
	switch setting {
	case protectedLiftAll:
		return nil
	case protectedLiftCode:
		var held []string
		for _, p := range paths {
			if !CodeDir(p, true) {
				held = append(held, p)
			}
		}
		return held
	}
	return paths
}

// protectedAnyRepo reports whether path is one only the user changes in every repo: under
// protectedEveryRepo, or a root protectedMakefiles name.
func protectedAnyRepo(path string, anyCase bool) bool {
	if protectedUnder(path, protectedEveryRepo, anyCase) {
		return true
	}
	return slices.ContainsFunc(protectedMakefiles, func(name string) bool {
		return path == name || anyCase && strings.EqualFold(path, name)
	})
}

// protectedUnder reports whether path starts with one of dirs (protectedPrefix).
func protectedUnder(path string, dirs []string, anyCase bool) bool {
	return slices.ContainsFunc(dirs, func(dir string) bool { return protectedPrefix(path, dir, anyCase) })
}

// protectedPrefix reports whether path starts with dir. With anyCase it compares a rune at a time as
// strings.EqualFold does, by Unicode simple case folding. So it reads the long s (ſ) as s and the
// Kelvin sign as k, as macOS's case-insensitive APFS does: there hookſ/x.sh is hooks/x.sh. macOS's
// grep -i, which bash's protected_paths ran before it asked this, matches neither, so on those two
// letters this holds a path the grep missed. On ASCII paths the two agree.
func protectedPrefix(path, dir string, anyCase bool) bool {
	if !anyCase {
		return strings.HasPrefix(path, dir)
	}
	for _, d := range dir {
		r, n := utf8.DecodeRuneInString(path)
		if n == 0 || !strings.EqualFold(string(r), string(d)) {
			return false
		}
		path = path[n:]
	}
	return true
}
