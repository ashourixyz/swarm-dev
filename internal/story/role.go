// Package story holds the rules bash's build_story (bin/lib/build.sh) read a story by before it starts
// a builder: the role it is built as (Role), the path its brief names it by (Path) and the check that
// the main checkout holds no edit to it that origin lacks (Unpushed).
package story

import (
	"errors"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/agentnames"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/pathhash"
)

// The front-matter keys Role reads.
const (
	roleKeyKind     = "kind"
	roleKeyRisk     = "risk"
	roleKeyAttempts = "attempts"
	roleKeyEasy     = "easy"
)

// The roles Role gives besides a story's own kind.
const (
	RoleCode       = "code"
	RoleRisky      = "code-risky"
	RoleSonnet     = "code-sonnet"
	RoleEscalate   = "escalate"
	roleRiskHigh   = "high"
	roleEasyTrue   = "true"
	roleLogNameCol = 2 // agents.tsv's name, its third tab-separated field
)

// Roles is every role Role gives a story but its kind, which is any kind a story names.
func Roles() []string { return []string{RoleEscalate, RoleCode, RoleRisky, RoleSonnet} }

// roleAttemptsRE is the attempts: value story_role takes: a non-negative whole number with no leading zero.
var roleAttemptsRE = regexp.MustCompile(`^(0|[1-9][0-9]*)$`)

// roleSpace is what bash's [[:space:]] matches in the C locale, which story_role trims off easy:'s end.
const roleSpace = " \t\n\v\f\r"

// RoleIn is what Role reads: the board and project as bash holds them, AGENT_KINDS, the
// escalate_after and sonnet_share settings, and the agents.tsv log (AGENTS_LOG) with AGENT_NAME_MAX.
type RoleIn struct {
	Store         iface.Store
	Board         string
	ProjectDir    string
	AgentKinds    []string
	EscalateAfter int
	SonnetShare   int
	AgentsLog     string
	AgentNameMax  int
}

// Role is story_role <slug>: the role slug's story is built as. A kind in AgentKinds (an empty kind is
// code) whose attempts: has reached EscalateAfter (> 0) is escalate; else any kind but code is
// itself; code with risk: high is code-risky; with SonnetShare N > 0, a code story marked easy: true
// (trailing whitespace trimmed) whose slug's POSIX cksum mod N is 0 and that agents.tsv has no line
// for is code-sonnet, so only a first attempt is sampled; every other story is code. kind: and risk:
// are fm's (the first line anywhere), attempts: and easy: get_fm's (the front matter alone), each with
// the item's board state over it. A missing story, an attempts: that is not a whole number, or a story
// that cannot be read fails, with the line story_role printed as the error's text.
func Role(in RoleIn, slug string) (string, error) {
	story := in.Board + "/stories/" + slug + ".md"
	if !in.Store.IsFile(story) {
		return "", errors.New("no story " + story)
	}
	r := frontmatter.Reader{Store: in.Store, Board: in.Board, ProjectDir: in.ProjectDir}
	kind, err := roleValue(r.FM, story, roleKeyKind)
	if kind == "" {
		kind = RoleCode
	}
	risk, err2 := roleValue(r.FM, story, roleKeyRisk)
	attempts, err3 := roleValue(r.GetFM, story, roleKeyAttempts)
	if err := errors.Join(err, err2, err3); err != nil {
		return "", errors.New(story + ": cannot read it: " + err.Error())
	}
	if attempts == "" {
		attempts = "0"
	}
	if !roleAttemptsRE.MatchString(attempts) {
		return "", errors.New(story + ": attempts must be a non-negative whole number, not '" + attempts + "'")
	}
	if roleAgentKind(in.AgentKinds, kind) && in.EscalateAfter > 0 && roleReached(attempts, in.EscalateAfter) {
		return RoleEscalate, nil
	}
	if kind != RoleCode {
		return kind, nil
	}
	if risk == roleRiskHigh {
		return RoleRisky, nil
	}
	return roleSampled(in, r, story, slug)
}

// roleSampled is Role's last arm, for a code story with no risk: high: code-sonnet or code.
func roleSampled(in RoleIn, r frontmatter.Reader, story, slug string) (string, error) {
	easy, err := roleValue(r.GetFM, story, roleKeyEasy)
	if err != nil {
		return "", errors.New(story + ": cannot read it: " + err.Error())
	}
	if strings.TrimRight(easy, roleSpace) != roleEasyTrue || in.SonnetShare <= 0 {
		return RoleCode, nil
	}
	if pathhash.CRC(slug)%uint32(in.SonnetShare) != 0 || roleLogged(in, agentnames.Cut(slug, in.AgentNameMax)) {
		return RoleCode, nil
	}
	return RoleSonnet, nil
}

// roleValue is read(item, key)'s value as bash's $( ) took it: every trailing newline dropped.
func roleValue(read func(item, key string) ([]byte, bool, error), item, key string) (string, error) {
	out, _, err := read(item, key)
	return strings.TrimRight(string(out), "\n"), err
}

// roleAgentKind is agent_kind: kind is one an agent builds (an empty kind is code, which Role has set).
func roleAgentKind(kinds []string, kind string) bool { return slices.Contains(kinds, kind) }

// roleReached says whether attempts, a whole number, is at least after. One too long for an int64,
// which bash's arithmetic would wrap, is read as reached.
func roleReached(attempts string, after int) bool {
	n, err := strconv.ParseInt(attempts, 10, 64)
	return err != nil || n >= int64(after)
}

// roleLogged says whether agents.tsv has a line whose third field is name. A log that cannot be read
// has none, as the awk's 2>/dev/null left it.
func roleLogged(in RoleIn, name string) bool {
	data, err := in.Store.ReadFile(in.AgentsLog)
	if err != nil {
		return false
	}
	for line := range strings.SplitSeq(string(data), "\n") {
		if f := strings.Split(line, "\t"); len(f) > roleLogNameCol && f[roleLogNameCol] == name {
			return true
		}
	}
	return false
}
