package main

// review_idle.go reads what the review-idle: line takes (stalls.ReviewIdleLines): for each story
// stalls.ReviewCandidates names, its review agent in herdr's list, its agents.tsv role, its session's
// newest own work and background tasks, and the PR its brief names. swarm.sh stalls prints the line
// with its other stalls, after stall_minutes; the _review-idle entry prints it alone, for wait --lead's
// queue, after the wait its --wait flag gives.

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/herdr"
	"github.com/redscaresu/swarm-dev/internal/bgtasks"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/config"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/sessions"
	"github.com/redscaresu/swarm-dev/internal/stalls"
	"github.com/redscaresu/swarm-dev/internal/touchesrows"
)

// The files and settings the review-idle: line reads.
const (
	stallMinutesKey     = "stall_minutes"
	agentsTSV           = "agents.tsv"
	reviewBriefPrefix   = "review-"
	envClaudeProjects   = "CLAUDE_PROJECTS_DIR"
	claudeProjectsDir   = "projects"
	claudeDefaultConfig = ".claude"
)

// reviewIdleWaitFlag is _review-idle's one flag: how many seconds a review agent's session does no own
// work before its line, in place of stall_minutes. The lead queue passes its stop grace.
const reviewIdleWaitFlag = "--wait"

// exitReviewIdleUnread is _review-idle's exit when herdr's list on stdin does not parse, so wait
// --lead keeps the review-idle: lines it saw.
const exitReviewIdleUnread = 2

func init() {
	// The lead queue's _lead-queue (lead_queue.go) runs it in-process with the poll's herdr list on stdin.
	register("_review-idle", entry{needsFrame: true, run: func(c *call) int { return reviewIdleCmd(c, herdr.Runner{}) }})
}

// reviewIdleCmd is the _review-idle entry, `binary_run _review-idle [--wait <seconds>] <<< <herdr agent
// list>`. It reads only the stories that have a review brief (reviewBoard), and prints
// stalls.ReviewIdleLines, one a line, after --wait's seconds of no own work, or stall_minutes with no
// flag. It reads stdin only when a story is a candidate. It runs once a wait --lead poll, so it starts
// no git and no bash. It exits 0; exitUsage when its arguments are not the flag and a whole number of
// seconds above 0; 1 when a story with a brief cannot be read, and exitReviewIdleUnread when stdin
// holds no herdr list. It writes nothing.
func reviewIdleCmd(c *call, runner iface.AgentRunner) int {
	wait, err := reviewIdleWait(c.args)
	if err != nil {
		return c.die(exitUsage, "_review-idle "+err.Error())
	}
	now, err := clock.Now()
	if err != nil {
		return c.die(1, "_review-idle: "+err.Error())
	}
	r := stallsRead{c: c}
	b, err := r.reviewBoard(float64(now.UnixNano()) / float64(time.Second))
	if err != nil {
		return c.die(1, "_review-idle: "+err.Error())
	}
	b.ReviewWait = wait
	if err := r.reviewAgents(&b, runner, func() ([]byte, error) { return io.ReadAll(c.stdin) }); err != nil {
		return c.die(exitReviewIdleUnread, "_review-idle: "+err.Error())
	}
	for _, l := range stalls.ReviewIdleLines(b) {
		if _, err := fmt.Fprintln(c.stdout, l); err != nil {
			return c.die(1, "_review-idle: writing the lines: "+err.Error())
		}
	}
	return 0
}

// reviewIdleWait is the seconds _review-idle's arguments give: 0, so stall_minutes stands, with none;
// the number after --wait, a whole number above 0; else an error that says what they should be.
func reviewIdleWait(args []string) (int64, error) {
	if len(args) == 0 {
		return 0, nil
	}
	usage := "takes no arguments or " + reviewIdleWaitFlag + " <seconds>, and was given " + strconv.Quote(strings.Join(args, " "))
	if len(args) != 2 || args[0] != reviewIdleWaitFlag {
		return 0, errors.New(usage)
	}
	n, err := strconv.ParseInt(args[1], 10, 64)
	if err != nil || n <= 0 {
		return 0, errors.New(reviewIdleWaitFlag + " is a whole number of seconds above 0, not " + strconv.Quote(args[1]))
	}
	return n, nil
}

// reviewBoard is a stalls.Board at now that holds only the stories on the board with a review brief,
// .swarm/briefs/review-<slug>.md, each with its front matter and review files (reviewIdleFiles): all
// ReviewCandidates reads. A brief of a story no longer on the board is passed over.
func (r stallsRead) reviewBoard(now float64) (stalls.Board, error) {
	st, f := r.c.store, r.c.frame
	b := stalls.Board{Now: now, Stories: map[string]stalls.Story{}}
	briefs, err := st.Glob(r.project(".swarm", stepUpBriefsDir), reviewBriefPrefix+"*"+boardFileExt)
	if err != nil {
		return b, err
	}
	for _, p := range briefs {
		slug := strings.TrimSuffix(strings.TrimPrefix(filepath.Base(p), reviewBriefPrefix), boardFileExt)
		file := filepath.Join(f.board, "stories", slug+boardFileExt)
		if !r.exists(file) {
			continue
		}
		fm, err := touchesrows.Front(st, file, r.project(".swarm", "board-state", "stories"))
		if err != nil {
			return b, err
		}
		s := stalls.Story{FM: fm}
		r.reviewIdleFiles(&s, slug)
		b.Stories[slug] = s
	}
	return b, nil
}

// reviewIdleFiles sets what ReviewCandidates reads of a story's review files on s: whether its findings
// file, stop note and review brief are there, and the findings file's and the brief's mtimes, which
// tell a findings file from an earlier round. swarm.sh stalls and _review-idle both read them so.
func (r stallsRead) reviewIdleFiles(s *stalls.Story, slug string) {
	findings := r.project(".swarm", "reviews", slug+boardFileExt)
	brief := r.project(".swarm", stepUpBriefsDir, reviewBriefPrefix+slug+boardFileExt)
	s.Findings, s.FindingsAt = r.exists(findings), r.mtime(findings)
	s.Briefed, s.BriefAt = r.exists(brief), r.mtime(brief)
	s.Stopped = r.exists(r.project(".swarm", "reviews", slug+".stop"+boardFileExt))
}

// stallMinutes is the stall_minutes setting, or its default when the frame holds no whole number above 0.
func (r stallsRead) stallMinutes() int {
	if n, err := strconv.Atoi(r.c.frame.setting(stallMinutesKey)); err == nil && n > 0 {
		return n
	}
	s, _ := config.Defaults().Get(stallMinutesKey)
	n, _ := strconv.Atoi(s.Value)
	return n
}

// reviewAgents sets the ReviewAgent of each story stalls.ReviewCandidates names on b whose review
// agent list gives in this project's panes, under a name whose last agents.tsv line has the review
// role. It is Idle only when herdr's status is idle or done and its session log's turn has ended
// (bgtasks.Between), since herdr can read idle while a foreground tool runs. list is read once, only
// when there is a candidate; its error is for a list that cannot be read or parsed. A session that
// cannot be scanned counts as not idle, or as having a background task, so it gets no line. A background
// task counts for stall_minutes whatever b's ReviewWait.
func (r stallsRead) reviewAgents(b *stalls.Board, runner iface.AgentRunner, list func() ([]byte, error)) error {
	b.StallMinutes = r.stallMinutes()
	cands := stalls.ReviewCandidates(*b)
	if len(cands) == 0 {
		return nil
	}
	data, err := list()
	if err != nil {
		return fmt.Errorf("herdr agent list could not be read: %w", err)
	}
	agents, err := stalls.Listed(data, r.ownPanes())
	if err != nil {
		return err
	}
	status := map[string]string{}
	for _, a := range agents {
		status[a.Name] = a.Status
	}
	log := r.project(".swarm", agentsTSV)
	tsv, _ := r.c.store.ReadFile(log)
	projects := claudeProjects()
	ses := sessions.Sessions{Store: r.c.store, Projects: projects}
	for _, slug := range cands {
		name := stalls.ReviewName(slug)
		st, ok := status[name]
		if !ok || !stalls.IsReviewAgent(string(tsv), name) {
			continue
		}
		a := &stalls.ReviewAgent{}
		lines, _ := ses.Log(ses.SessionID(log, name))
		// herdr can read idle all through a turn: the log's turn must have ended too (bgtasks.Between).
		if stalls.IdleStatus(st) {
			a.Idle, _ = bgtasks.Between(lines, st, runner)
		}
		if a.Idle {
			if t, ok := sessionNewest(r.c, log, name, projects); ok {
				a.LastWork = float64(t)
			}
			tasks, err := bgtasks.Scan(lines)
			running := true
			if err == nil {
				running, err = tasks.Running(strconv.Itoa(b.StallMinutes), "", b.Now, runner)
			}
			a.Background = running || err != nil
			if brief, err := r.c.store.ReadFile(r.project(".swarm", stepUpBriefsDir, reviewBriefPrefix+slug+boardFileExt)); err == nil {
				a.PR = stalls.BriefPR(string(brief), slug)
			}
		}
		s := b.Stories[slug]
		s.ReviewAgent = a
		b.Stories[slug] = s
	}
	return nil
}

// claudeProjects is the folder Claude Code keeps its session logs under, as bash's CLAUDE_PROJECTS:
// CLAUDE_PROJECTS_DIR, else CLAUDE_CONFIG_DIR's projects, else HOME's .claude/projects.
func claudeProjects() string {
	if d := os.Getenv(envClaudeProjects); d != "" {
		return d
	}
	if d := os.Getenv(envClaudeConfig); d != "" {
		return filepath.Join(d, claudeProjectsDir)
	}
	return filepath.Join(os.Getenv(envUserHome), claudeDefaultConfig, claudeProjectsDir)
}
