package waitagent

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/agentnames"
	"github.com/redscaresu/swarm-dev/internal/eventsoutcome"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/report"
	"github.com/redscaresu/swarm-dev/internal/stall"
)

// RulesModelErrorChars is MODEL_ERROR_CHARS: how much of a model-error stop's line ModelStuck keeps.
const RulesModelErrorChars = 200

// rulesOpenPRs is gh's -q filter: how many of the branch's PRs are not closed, so open or merged.
const rulesOpenPRs = `[.[] | select(.state != "CLOSED")] | length`

// rulesKind and rulesTarget are where an events.tsv row holds its command and its target, counted
// from 0 (awk's $2 and $3).
const (
	rulesKind   = 1
	rulesTarget = 2
)

const (
	rulesOK         = "ok"          // the outcome of a command that did its work
	rulesLogin      = "login:"      // what a login incident's outcome starts with
	rulesUsageLimit = "usage-limit" // a usage-limit event's command
	rulesBacklogArg = "--backlog"   // the target of the backlog conductor's conduct row
	rulesLoginLine  = "login: Login expired"
)

// rulesNudged are the kinds of story an idle builder is nudged for; one with no kind is code.
var rulesNudged = []string{"", "code", "docs", "chore"}

// rulesPassedOver start the outcomes of the incidents that neither open nor end a login episode.
var rulesPassedOver = []string{"api-error:", "model-error:", "auto-denied:", "stalled:", "sign-blocked:", "sign-clear:"}

// RulesNudgeDeps is what NudgeReason reads.
type RulesNudgeDeps struct {
	Stories  [][]string                        // story_rows, as stall.StoryRows splits them
	Board    string                            // BOARD: the board's folder
	FM       func(file, key string) string     // $(fm <file> <key>), empty when it cannot be read
	RepoDir  func(name string) (string, error) // repo_dir
	Repo     iface.Repo                        // git
	GitBound time.Duration                     // WAIT_GIT_SECONDS
	Host     iface.CodeHost                    // gh
	GhBound  time.Duration                     // WAIT_GH_SECONDS
}

// NudgeReason is nudge_reason <name>: why an idle builder is nudged, and true, when name builds a
// ready code, docs or chore story with no open or merged PR on story/<slug>. A closed PR is an earlier
// attempt's. A name with no story (a conductor, a planner) is never nudged, and a repo that cannot be
// resolved, or a git or gh call that fails or is cut at its bound, counts as having a PR. The bash
// put no bound on its git read; here it has GitBound.
func NudgeReason(name string, d RulesNudgeDeps) (string, bool) {
	slug := stall.StoryFor(name, d.Stories)
	if slug == "" {
		return "", false
	}
	f := d.Board + "/stories/" + slug + ".md"
	// A story being built stays ready until its review.
	if !slices.Contains(rulesNudged, d.FM(f, "kind")) || d.FM(f, "status") != "ready" {
		return "", false
	}
	src, err := d.RepoDir(d.FM(f, "repo"))
	if err != nil {
		return "", false
	}
	url, ok := pastGit(PastDeps{Repo: d.Repo, GitBound: d.GitBound}, src, "remote", "get-url", "origin")
	if !ok {
		return "", false
	}
	ctx, cancel := context.WithTimeout(context.Background(), d.GhBound)
	defer cancel()
	r := d.Host.Run(ctx, "pr", "list", "-R", url, "--head", "story/"+slug, "--state", "all", "--json", "state", "-q", rulesOpenPRs)
	if r.Exit != 0 || strings.TrimRight(string(r.Stdout), "\n") != "0" {
		return "", false
	}
	return "you are idle and story/" + slug + " has no PR", true
}

// LoginIncident is login_incident <name>: it logs a login incident for name through incident
// (record_incident) once per expired login. events is events.tsv's text, empty when it cannot be read,
// and backlog is the backlog conductor's name (conductor_name backlog), empty when not known. Nothing is
// logged while name's last login incident is open: until an ok tell that sends a prompt (findings,
// nudge, resume, or a bare tell from before kinds), an ok start of name (story, agent, conduct,
// review-agent), or a later incident that is neither a login one nor one of rulesPassedOver.
func LoginIncident(events, name, backlog string, incident func(name, line string)) {
	open := false
	for line := range strings.Lines(events) {
		row := strings.Split(strings.TrimSuffix(line, "\n"), builderSep)
		kind, outcome := builderField(row, rulesKind), eventsoutcome.Outcome(row)
		if kind == "incident" {
			if builderField(row, rulesTarget) == name && !rulesPassed(outcome) {
				open = strings.HasPrefix(outcome, rulesLogin)
			}
			continue
		}
		if outcome == rulesOK && rulesReached(kind, builderField(row, rulesTarget), backlog) == name {
			open = false
		}
	}
	if !open {
		incident(name, rulesLoginLine)
	}
}

// rulesPassed is whether an incident's outcome is one LoginIncident passes over.
func rulesPassed(outcome string) bool {
	return slices.ContainsFunc(rulesPassedOver, func(p string) bool { return strings.HasPrefix(outcome, p) })
}

// rulesReached is the agent name an ok row's command prompted or started, or "" for a command that did
// neither. A row holds the raw slug or epic, so it is cut as agent_name cuts it; the backlog's conductor
// is backlog.
func rulesReached(kind, target, backlog string) string {
	switch kind {
	case "tell", "tell:findings", "tell:nudge", "tell:resume", "story", "agent":
	case "conduct":
		if target == rulesBacklogArg {
			return backlog
		}
		target = "conduct-" + target
	case "review-agent":
		target = "review-" + target
	default:
		return ""
	}
	return agentnames.Cut(target, report.AgentNameMax)
}

// UsageEvent is usage_event <name>: it logs a usage-limit event for name through event (record_event),
// unless name's newest row in events, events.tsv's text, is one.
// ponytail: one wait logs once per limit (its own flag); a new limit with no other event for name since
// the last is not logged again. A reset time in the event would tell them apart.
func UsageEvent(events, name string, event func(kind, name string)) {
	newest := ""
	for line := range strings.Lines(events) {
		row := strings.Split(strings.TrimSuffix(line, "\n"), builderSep)
		if builderField(row, rulesTarget) == name {
			newest = builderField(row, rulesKind)
		}
	}
	if newest != rulesUsageLimit {
		event(rulesUsageLimit, name)
	}
}

// ModelStuck is model_stuck <line>: wait's line for a model-error stop, its line cut to
// RulesModelErrorChars bytes, as bash's ${1:0:200} cuts in the C locale. In a UTF-8 locale bash counts
// characters, so there a longer line with a multibyte character in it keeps more.
func ModelStuck(line string) string {
	return "stuck: model error (" + line[:min(len(line), RulesModelErrorChars)] + ")"
}
