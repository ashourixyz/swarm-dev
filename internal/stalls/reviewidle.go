package stalls

// The review-idle: line: a review agent whose turn ended with no review file and no stop note, so its
// conductor counts the review as running and nothing else names it.

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/report"
)

// ReviewAgent is a story's review agent as the adapters read it, for a story ReviewCandidates names.
type ReviewAgent struct {
	Idle       bool    // herdr lists it in this project's panes in one of idleStates, and its session's turn has ended
	LastWork   float64 // its session's newest own work, epoch seconds; 0 when no log or no such entry
	Background bool    // its session has a background task that counts (bgtasks' Running), such as a wait-pr
	PR         string  // the PR URL on its brief's first line (BriefPR), "" when none
}

// The words the review-idle: line reads.
const (
	reviewPrefix    = "review-"            // a review agent's name is this and the story's slug
	reviewRole      = "review"             // agents.tsv's role for a review agent
	noPRURL         = "<PR URL>"           // the exit's placeholder when the brief names no PR
	briefPRStart    = "Review "            // the review brief's first line starts with it, then the PR URL
	briefPRSep      = ", the PR of story " // and goes on with it, then the slug
	agentsRoleCol   = 1
	agentsNameCol   = 2
	defaultStallMin = 30 // stall_minutes' default (bin/settings/*-stall_minutes)
)

// ReviewName is the name a story's review agent runs under, cut as agent_name cuts it.
func ReviewName(slug string) string { return report.AgentName(reviewPrefix + slug) }

// ReviewCandidates are the stories, sorted, whose review agent may sit idle with nothing written: a
// story an agent builds, ready or in review (a re-review after a new push moves the passed findings
// aside and leaves the story in review), with a review brief, no findings file from its review agent's
// start on (roundFindings) and no stop note. The brief, not an ok review-agent line, marks a review
// start, since a start cut short after it sent the brief logs no ok line and leaves its agent running.
// Only these need herdr and a session read.
func ReviewCandidates(b Board) []string {
	var out []string
	for _, s := range b.slugs() {
		st := b.Stories[s]
		status := st.FM["status"]
		if (status == statusReady || status == statusReview) && agentBuilt(st.FM) && st.Briefed && !st.roundFindings() && !st.Stopped {
			out = append(out, s)
		}
	}
	return out
}

// roundFindings reports whether the story's findings file is its review agent's: there, and written
// no earlier than the brief that agent started on. Each round that starts later in the same session
// (review-agent --next) moves the file aside first, and --recheck writes it afresh, so the brief's
// time is before every round's file. A file left from an earlier round would otherwise read as the
// current round done, and hide an agent that stopped in it.
func (s Story) roundFindings() bool { return s.Findings && s.FindingsAt >= s.BriefAt }

// ReviewIdleLines is the review-idle: line of each candidate (ReviewCandidates) whose review agent
// herdr shows idle, with no background task, and whose session did no own work for the board's review
// wait (reviewWait). The line names that wait in whole minutes, rounded up, never the minutes elapsed,
// so wait --lead, which dedupes whole lines, prints it once.
func ReviewIdleLines(b Board) []string {
	wait := b.reviewWait()
	minutes := (wait + secondsPerMinute - 1) / secondsPerMinute
	var out []string
	for _, s := range ReviewCandidates(b) {
		a := b.Stories[s].ReviewAgent
		if a == nil || !a.Idle || a.Background || a.LastWork == 0 || b.Now-a.LastWork < float64(wait) {
			continue
		}
		pr := a.PR
		if pr == "" {
			pr = noPRURL
		}
		name := ReviewName(s)
		out = append(out, fmt.Sprintf("review-idle: %s (%s idle %d min, no review file), exit: swarm.sh close %s, then swarm.sh review-agent %s %s",
			s, name, minutes, name, s, pr))
	}
	return out
}

// reviewWait is how many seconds a review agent's session does no own work before its review-idle:
// line: ReviewWait when positive (the lead's stop grace), else stall_minutes, else its default.
func (b Board) reviewWait() int64 {
	if b.ReviewWait > 0 {
		return b.ReviewWait
	}
	minutes := b.StallMinutes
	if minutes <= 0 {
		minutes = defaultStallMin
	}
	return int64(minutes) * secondsPerMinute
}

// IsReviewAgent reports whether agents.tsv's text (its lines: date, role, name, ...) has name's last
// line with the review role. A builder can share the name: story review-x's builder and story x's
// review agent are both review-x.
func IsReviewAgent(agentsTSV, name string) bool {
	role := ""
	for _, l := range strings.Split(agentsTSV, "\n") {
		f := strings.Split(l, "\t")
		if len(f) > agentsNameCol && f[agentsNameCol] == name {
			role = f[agentsRoleCol]
		}
	}
	return role == reviewRole
}

// BriefPR is the PR URL on the first line of a story's review brief, which ReviewBrief writes as
// `Review <PR URL>, the PR of story <slug>, ...`, or "" when the line is not of that form for slug.
func BriefPR(brief, slug string) string {
	first, _, _ := strings.Cut(brief, "\n")
	rest, ok := strings.CutPrefix(first, briefPRStart)
	if !ok {
		return ""
	}
	url, tail, ok := strings.Cut(rest, briefPRSep)
	if !ok || !strings.HasPrefix(url, "https:") || strings.ContainsAny(url, " ,") ||
		tail != slug && !strings.HasPrefix(tail, slug+",") {
		return ""
	}
	return url
}

// IdleStatus reports whether herdr's status for an agent says its turn has ended (idleStates).
func IdleStatus(status string) bool { return slices.Contains(idleStates, status) }

// slugs is every story on the board, sorted.
func (b Board) slugs() []string {
	out := make([]string, 0, len(b.Stories))
	for s := range b.Stories {
		out = append(out, s)
	}
	sort.Strings(out)
	return out
}
