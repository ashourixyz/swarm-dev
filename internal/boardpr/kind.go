package boardpr

import (
	"path"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// The kinds of board PR, as Kind gives them.
const (
	kindPlan      = "plan"
	kindAgreement = "agreement"
	kindRetro     = "retro file"
	kindFinish    = "finish"
	kindHold      = "hold"
	kindEdit      = "story-scope edit"
)

// The name prefixes Kind reads: a plan names an HLD (plan-) or an epic (scope-), an agreement either,
// and a retro file a retro.
const (
	kindPlanPrefix   = "plan-"
	kindScopePrefix  = "scope-"
	kindAgreePrefix  = "agree-"
	kindRetroPrefix  = "retro-"
	kindFinishPrefix = "finish-"
	kindDropPrefix   = "drop-"
	kindHoldPrefix   = "hold-"
)

// The board's folders a name can name a file in.
const (
	kindHLDDir    = "/hld"
	kindEpicsDir  = "/epics"
	kindRetrosDir = "/retros"
)

// kindExt ends every file Names reads; kindReadme is the README's name made clean, never a name.
const (
	kindExt    = ".md"
	kindReadme = "readme"
)

// Kind is board_pr_kind: board PR name's kind. A plan (plan-<hld>, scope-<epic>), agreement
// (agree-<hld or epic>) or retro file (retro-<x>) name counts only when Names finds the HLD, epic or
// retro in board (the PR's worktree's); a story slug such as plan-hld-gaps, scope-creep or
// retro-goals-step is a story-scope edit. finish-<x> and drop-<x> are finish, and hold-<x> hold.
func Kind(st iface.Store, name, board string) string {
	_, x, _ := strings.Cut(name, "-")
	switch {
	case kindIs(name, kindPlanPrefix):
		if Names(st, board+kindHLDDir, x) {
			return kindPlan
		}
	case kindIs(name, kindScopePrefix):
		if Names(st, board+kindEpicsDir, x) {
			return kindPlan
		}
	case kindIs(name, kindAgreePrefix):
		if Names(st, board+kindHLDDir, x) || Names(st, board+kindEpicsDir, x) {
			return kindAgreement
		}
	case kindIs(name, kindRetroPrefix):
		if Names(st, board+kindRetrosDir, x) {
			return kindRetro
		}
	case kindIs(name, kindFinishPrefix), kindIs(name, kindDropPrefix):
		return kindFinish
	case kindIs(name, kindHoldPrefix):
		return kindHold
	}
	return kindEdit
}

// kindIs reports whether name is prefix and at least one byte more, as case's <prefix>?* matches.
func kindIs(name, prefix string) bool {
	return len(name) > len(prefix) && strings.HasPrefix(name, prefix)
}

// Names is board_pr_names: whether a regular file dir/<f>.md, a symlink to one too, has <f> made clean
// equal to x, the name /hld and /epic give an agreement PR (agree-<x>). The README never counts.
// Made clean is lower-cased, each run of bytes outside a-z and 0-9 one -, and - trimmed from both
// ends. As bash read the names one per line, a name with a newline in it is one name per line.
func Names(st iface.Store, dir, x string) bool {
	if x == kindReadme {
		return false
	}
	files, err := st.Glob(dir, "*"+kindExt)
	if err != nil {
		return false
	}
	for _, f := range files {
		if fi, err := st.Stat(f); err != nil || !fi.Mode().IsRegular() {
			continue
		}
		// $(basename ...) drops the name's trailing newlines.
		base := strings.TrimRight(strings.TrimSuffix(path.Base(f), kindExt), "\n")
		for line := range strings.SplitSeq(base, "\n") {
			if kindClean(line) == x {
				return true
			}
		}
	}
	return false
}

// kindClean is name lower-cased, each run of bytes outside a-z and 0-9 one -, and - trimmed from both
// ends, as tr and sed make it.
func kindClean(name string) string {
	var b strings.Builder
	dash := false
	for i := 0; i < len(name); i++ {
		c := name[i]
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		if c >= 'a' && c <= 'z' || c >= '0' && c <= '9' {
			b.WriteByte(c)
			dash = false
			continue
		}
		if !dash {
			b.WriteByte('-')
			dash = true
		}
	}
	return strings.Trim(b.String(), "-")
}

// KindLine is board_pr_kind_line, without its newline: open's line on stderr. A plan or agreement PR
// needs one codex-review pass before it merges (the commands run it before open, so it may be done);
// the other kinds none. How a PR lands is not here: merge and grants decide that.
func KindLine(st iface.Store, name, board string) string {
	kind := Kind(st, name, board)
	if kind == kindPlan || kind == kindAgreement {
		return "board-pr: " + name + " is a " + kind + " PR: it needs one swarm.sh codex-review pass before it merges; skip it if you ran it"
	}
	return "board-pr: " + name + " is a " + kind + " PR: no codex-review"
}
