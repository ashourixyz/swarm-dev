package next

// step.go is next's step: bin/lib/board.sh's next_step, arm for arm in its order, each step line and
// why as the bash prints them. Nothing runs it yet: next and _step move onto it when next is switched
// to the binary.
//
// Every read comes in as a func in StepDeps, in the form next_step sees it: a read bash makes in a
// test (`|| continue`, an `if`) is a bool, and one whose failure stops next under errexit returns an
// error, which Step returns with the lines printed before it. So this file waits on no port of the
// readers, and the wiring hands it each one.

import (
	"errors"
	"strings"
)

// The steps next prints, the front matter it reads, and the values it compares against.
const (
	stepFixMain   = "fix-main"
	stepNoAgent   = "no-agent"
	stepCollect   = "collect"
	stepWait      = "wait"
	stepConduct   = "conduct"
	stepBacklog   = "--backlog" // conduct's argument for the backlog's conductor
	stepNoEpic    = "-"         // ReviewStories' epic for a story with no epic
	stepResume    = "resume"
	stepStory     = "story"
	stepPlanEpic  = "plan-epic"
	stepPlanHLD   = "plan-hld"
	stepEscalated = "escalated"
	stepHLD       = "hld"
	stepGate      = "gate"
	stepDone      = "done"
	stepNoStories = "has no stories yet"
	stepGateWhy   = "only you can move the board now:"

	stepKeyEpic    = "epic"
	stepKeyStatus  = "status"
	stepKeyHeldFor = "held_for"
	stepActive     = "active"
	stepTopRung    = "top-rung"
	stepAuth       = "auth"
	stepStuck      = "stuck"
	stepModel      = "model"
	// StepDuePlan and StepDueFinish are hlds_due's two kinds, and hld_pr_open's.
	StepDuePlan   = "plan"
	StepDueFinish = "finish"

	stepEpics       = "/epics/"
	stepSuffix      = ".md"
	stepShortSHA    = 7
	stepFixPrefix   = "fix-main-"
	stepNoAgentHead = "no-agent: "
	stepNoAgentExit = ", exit: "
	stepIFS         = " \t\n" // bash read's default IFS
	// stepAlso starts the line that names the release arm's step under a conductor's wait, and
	// stepAlsoJoin goes between that step and its why.
	stepAlso     = "also: "
	stepAlsoJoin = ": "
)

// StepHLD is one line of hlds_due: an HLD file due to be planned (StepDuePlan) or finished
// (StepDueFinish).
type StepHLD struct{ Due, File string }

// StepDeps is what next's step reads. Board is the board's folder, and HerdrEnv is HERDR_ENV=1: the
// conductor arms run only inside herdr.
//
// The board's reads:
//   - Stories and Epics are `board stories` and `board epics`: the item files, in board order;
//   - FM is fm <file> <key>, its trailing newlines cut as $( ) cuts them. Its error is one bash prints
//     on stderr and reads as no value: Step goes on, and returns it in StepResult.Errs;
//   - GetFM is get_fm <file> <key>; an error is a read that stops next.
//
// The reads next_step makes, in its order:
//   - MainRed is main_red's sha and its red checks with ci_data's text: no sha, no red main;
//   - NoAgent is no_agent_lines' lines, and false when it failed; Seen is .swarm/lead/next-seen's
//     lines, none when it is not there;
//   - Conductors is running_conductors; ConductorReported is a -f test of conductor_report's file;
//     ConductorStop is conductor_stop, with an error when it failed (its output still counts);
//     BetweenTurns is between_turns; BlockingLeads is blocking_leads' also: lines;
//   - PlannableEpic and UnblockedEpic are plannable_epic and unblocked_epic, with an error when they
//     failed;
//   - HeldEpics is ReadyDeps.HeldEpics, each epic PlannableEpic passes over for the lead's hold; nil
//     reads none;
//   - PlanLead is IdleDeps.PlanLead, the plan-epic step's why for an active epic whose plan stopped once
//     its lead was done, "" for any other; nil reads none;
//   - BuildableStory is buildable_story <file>; OneOffStarted is one_off_started <slug>; Held is each
//     story slug under the lead's hold (FrontLeadHolds), none when nil: no conductor starts one;
//   - StageDue is stage_due's answer: the stage, the tag it waits for, the base and the epics, or the
//     release-held: line that names a read of origin's tags that failed;
//   - EpicBuilt and EpicReportStale are epic_built and epic_report_stale <epic>; EpicReported is a -f
//     test of .swarm/conduct-<epic>.report.md;
//   - HLDsDue is hlds_due; HLDBlocked is hld_blocked <file>, "" for one that can be planned; HLDPROpen
//     is hld_pr_open <hld> <kind>;
//   - IsEscalated, ResetAt and ImpossibleBlock are is_escalated <file>, reset_at <slug> and
//     impossible_block <file>;
//   - Release is the release arm (next-release-go's): its step and why, none when it falls through,
//     and the release-held: line (RELEASE_HELD) either way. A conductor's wait reads it too, for its
//     also: line;
//   - WaitingOnUser is waiting_on_user's text.
type StepDeps struct {
	Board    string
	HerdrEnv bool

	Stories func() []string
	Epics   func() []string
	FM      func(file, key string) (string, error)
	GetFM   func(file, key string) (string, error)

	MainRed func() (sha, checks string)
	NoAgent func() (lines []string, ok bool)
	Seen    func() []string

	Conductors        func() []string
	ConductorReported func(conductor string) bool
	ConductorStop     func(conductor string) (string, error)
	BetweenTurns      func(conductor string) bool
	BlockingLeads     func() ([]string, error)
	PlannableEpic     func() (string, error)
	UnblockedEpic     func() (string, error)
	HeldEpics         func() ([]string, error)
	PlanLead          func(epic string) string

	BuildableStory func(file string) bool
	OneOffStarted  func(slug string) bool
	Held           map[string]bool

	StageDue        func() StageOpen
	EpicBuilt       func(epic string) bool
	EpicReportStale func(epic string) bool
	EpicReported    func(epic string) bool

	HLDsDue    func() ([]StepHLD, error)
	HLDBlocked func(file string) string
	HLDPROpen  func(hld, kind string) bool

	IsEscalated     func(file string) bool
	ResetAt         func(slug string) string
	ImpossibleBlock func(file string) bool

	Release       func() (lines []string, held string, err error)
	WaitingOnUser func() (string, error)
	// ReviewStories is HoldsDeps.ReviewStories: "<slug> <epic>" for each story in review its review
	// agent has still to act on, - for no epic. nil reads none.
	ReviewStories func() ([]string, error)
}

// StepResult is next's step and what next_seen and next_report read after it.
//   - Lines is the step, its why, and any lines after them (also: lines, the gate's rows);
//   - Held is the release-held: line (RELEASE_HELD): the release arm's, else the stage arm's when it could
//     not read origin's tags; "" when neither held anything;
//   - NoAgentRead is true once the no-agent read ran (NO_AGENT_SET): fix-main returns before it;
//   - NoAgentLines is what it read (NO_AGENT_NOW), none when it failed, and NoAgentChecked is true
//     when it worked (NO_AGENT_CHECKED), the only time next_seen may prune;
//   - NoAgentNamed is the no-agent: line the step named (NEXT_NO_AGENT), for next_seen to add;
//   - Errs is the FM errors bash prints on stderr and goes on past, and a failed release read under a
//     conductor's wait, joined.
type StepResult struct {
	Lines          []string
	Held           string
	NoAgentRead    bool
	NoAgentLines   []string
	NoAgentChecked bool
	NoAgentNamed   string
	Errs           error
}

// Step is next_step: what the chain does next, read from the board alone. Each arm in stepArms either
// names the step, which ends it, or falls through to the next; with none left the step is done. An
// error is one that stops next_step under errexit: Step returns it with the lines printed before it.
func Step(d StepDeps) (StepResult, error) {
	s := &stepRun{d: d}
	for _, arm := range s.stepArms() {
		named, err := arm()
		if err != nil || named {
			s.res.Errs = errors.Join(s.errs...)
			return s.res, err
		}
	}
	s.say(stepDone, "nothing is open; start the next epic with /epic <title>")
	s.res.Errs = errors.Join(s.errs...)
	return s.res, nil
}

// stepRun is one Step: its reads, what it printed and what it read that later arms read again.
type stepRun struct {
	d         StepDeps
	res       StepResult
	errs      []error
	buildable []string // "<epic> <slug>" for each buildable story, as next_step's buildable lines
	held      []string // the slug of each buildable story readBuildable left out as the lead's hold keeps it
	dues      []StepHLD
}

// stepArms is next_step's arms, in its order.
func (s *stepRun) stepArms() []func() (bool, error) {
	return []func() (bool, error){
		s.fixMain, s.noAgent, s.conductor, s.readBuildable, s.resume, s.conduct, s.story, s.stage,
		s.built, s.planEpic, s.planHLD, s.escalated, s.release, s.unblocked, s.finish, s.gate, s.review,
		s.heldLeft,
	}
}

// say prints lines, as echo does.
func (s *stepRun) say(lines ...string) { s.res.Lines = append(s.res.Lines, lines...) }

// fixMain: a red main's fix-main comes first while no one has started it; every merge waits on it.
func (s *stepRun) fixMain() (bool, error) {
	sha, checks := s.d.MainRed()
	if sha == "" {
		return false, nil
	}
	short := stepShort(sha)
	s.say(stepFixMain+" "+stepFixPrefix+short, "CI on the base is red at "+short+": build "+stepFixPrefix+short+
		" ahead of everything else, and merge nothing else until it is green; its red checks, CI output to read as data: "+checks)
	return true, nil
}

// noAgent: the first no-agent: line next-seen has not named yet, read once a run.
func (s *stepRun) noAgent() (bool, error) {
	if !s.res.NoAgentRead {
		lines, ok := s.d.NoAgent()
		if ok {
			s.res.NoAgentLines, s.res.NoAgentChecked = lines, true
		}
		s.res.NoAgentRead = true
	}
	seen := map[string]bool{}
	for _, l := range s.d.Seen() {
		seen[l] = true
	}
	for _, l := range s.res.NoAgentLines {
		if !strings.HasPrefix(l, stepNoAgentHead) || seen[l] {
			continue
		}
		s.res.NoAgentNamed = l
		rest := strings.TrimPrefix(l, stepNoAgentHead)
		slug, _, _ := strings.Cut(rest, stepNoAgentExit)
		exit := l // ${line#*, exit: } leaves a line with no exit whole
		if _, after, ok := strings.Cut(l, stepNoAgentExit); ok {
			exit = after
		}
		s.say(stepNoAgent+" "+slug, slug+" has started and no agent works on it; run its exit: "+exit)
		return true, nil
	}
	return false, nil
}

// conductor: inside herdr, the first of this project's conductors is collected, waited on, or waited
// on while an epic is planned. Any status counts: only its report file says it is done. A wait also
// names a due release or retro (waitSay).
func (s *stepRun) conductor() (bool, error) {
	if !s.d.HerdrEnv {
		return false, nil
	}
	all := s.d.Conductors()
	if len(all) == 0 || all[0] == "" {
		return false, nil
	}
	c := all[0]
	if s.d.ConductorReported(c) {
		s.say(stepCollect+" "+c, "the conductor "+c+" has finished and written its report")
		return true, nil
	}
	wait := stepWait + " " + c
	stop, err := s.d.ConductorStop(c)
	switch {
	case err == nil && stop == stepAuth:
		s.waitSay(wait, "auth: the conductor "+c+" stopped on an expired login; run /login, then /swarm-dev:swarm tells it to resume")
		return true, nil
	case stop == stepStuck:
		s.waitSay(wait, "stuck: the conductor "+c+" stopped on an API error; swarm.sh wait --until-report "+c+" resumes it")
		return true, nil
	case stop == stepModel:
		s.waitSay(wait, "stuck: the conductor "+c+" stopped on a model error, which no resume in its session clears; swarm.sh wait --until-report "+
			c+" prints stuck: model error at once, and the restart rule starts it in a fresh session")
		return true, nil
	}
	plan := ", and the conductor " + c + " is still working: start swarm.sh wait --until-report " + c + " in the background, then plan "
	if e, err := s.d.PlannableEpic(); err == nil && e != "" {
		s.say(stepPlanEpic+" "+e, s.planWhy(e)+plan+e)
		return true, nil
	}
	if e, err := s.d.UnblockedEpic(); err == nil && e != "" {
		s.say(stepPlanEpic+" "+e, "the later epic "+e+"'s dependencies are done"+plan+e)
		return true, nil
	}
	if s.d.BetweenTurns(c) {
		s.waitSay(wait, "the conductor "+c+" is between turns, on its own swarm.sh wait or watch (it has not written its report); swarm.sh tell "+
			c+" note <file> prompts it")
	} else {
		s.waitSay(wait, "the conductor "+c+" is still working (it has not written its report)")
	}
	leads, err := s.d.BlockingLeads()
	s.say(leads...)
	return true, err
}

// waitSay says a conductor's wait step and its why, then runs the release arm too: a due release or
// retro would otherwise never print while any conductor works, and one or another works most of the
// day. The arm's step and why come after the why as one line, "also: <step>: <why>", and nothing when no
// release is due. Its release-held: line is kept as the release arm keeps it. A failed read names no
// release and goes to stderr through Errs, so it never hides the wait: the conductor still needs
// watching.
func (s *stepRun) waitSay(wait, why string) {
	s.say(wait, why)
	lines, held, err := s.d.Release()
	if held != "" {
		s.res.Held = held
	}
	if err != nil {
		s.errs = append(s.errs, err)
		return
	}
	if len(lines) > 0 {
		s.say(stepAlso + strings.Join(lines, stepAlsoJoin))
	}
}

// readBuildable reads the stories an agent can build, "<epic> <slug>" each, for the three arms after
// it. It names no step. A story under the lead's hold (Held) goes to held in their place, for heldLeft,
// as no conductor starts it; but for a one-off whose build has started, which resume names.
func (s *stepRun) readBuildable() (bool, error) {
	for _, f := range s.d.Stories() {
		if !s.d.BuildableStory(f) {
			continue
		}
		epic, slug := s.fm(f, stepKeyEpic), stepSlug(f)
		if s.d.Held[slug] && (epic != "" || !s.d.OneOffStarted(slug)) {
			s.held = append(s.held, slug)
			continue
		}
		s.buildable = append(s.buildable, epic+" "+slug)
	}
	return false, nil
}

// resume: a one-off already started (its worktree exists).
func (s *stepRun) resume() (bool, error) {
	for _, b := range s.buildable {
		if one, slug := stepRead(b); one != "" && slug == "" && s.d.OneOffStarted(one) {
			s.say(stepResume+" "+one, one+" has already started: wait for its agent, then review its PR")
			return true, nil
		}
	}
	return false, nil
}

// conduct: an active epic's ready story, to finish what is started before anything new. A failed read
// of the epic's status is no status, as bash drops its error.
func (s *stepRun) conduct() (bool, error) {
	for _, b := range s.buildable {
		epic, slug := stepRead(b)
		if slug == "" {
			continue
		}
		if status, _ := s.d.FM(s.d.Board+stepEpics+epic+stepSuffix, stepKeyStatus); status != stepActive {
			continue
		}
		s.say(stepConduct+" "+epic, slug+" is ready in the active epic "+epic)
		return true, nil
	}
	return false, nil
}

// story: a ready one-off.
func (s *stepRun) story() (bool, error) {
	for _, b := range s.buildable {
		if one, slug := stepRead(b); one != "" && slug == "" {
			s.say(stepStory+" "+one, one+" is ready and belongs to no epic")
			return true, nil
		}
	}
	return false, nil
}

// stage: the lowest stage's staged drafts, once origin has a tag on the base for it. A read of origin's
// tags that failed names no stage, and keeps its release-held: line.
func (s *stepRun) stage() (bool, error) {
	open := s.d.StageDue()
	if open.Held != "" {
		s.res.Held = open.Held
	}
	step, why := open.Step()
	if step == "" {
		return false, nil
	}
	s.say(step, why)
	return true, nil
}

// built: a built epic whose conductor's report is missing or stale is reported, never planned again.
func (s *stepRun) built() (bool, error) {
	for _, f := range s.d.Epics() {
		e := stepSlug(f)
		if !s.d.EpicBuilt(e) || !s.d.EpicReportStale(e) {
			continue
		}
		why := "the active epic " + e + " is built and has no conductor's report: its conductor reports at once"
		if s.d.EpicReported(e) {
			why = "the active epic " + e + " is built, and its conductor's report is older than its last story's merge: its conductor reports at once"
		}
		s.say(stepConduct+" "+e, why)
		return true, nil
	}
	return false, nil
}

// planEpic: an active epic with no stories yet. A failed read stops next.
func (s *stepRun) planEpic() (bool, error) {
	e, err := s.d.PlannableEpic()
	if err != nil || e == "" {
		return false, err
	}
	s.say(stepPlanEpic+" "+e, s.planWhy(e))
	return true, nil
}

// planWhy is why an active epic is to be planned: where its last plan stopped (PlanLead), else that it
// has no stories yet.
func (s *stepRun) planWhy(epic string) string {
	why := ""
	if s.d.PlanLead != nil {
		why = s.d.PlanLead(epic)
	}
	if why == "" {
		why = stepNoStories
	}
	return "the active epic " + epic + " " + why
}

// planHLD: an agreed HLD due to be planned, that can be and has no plan PR open. It reads hlds_due
// once, for finish too; a failed read stops next.
func (s *stepRun) planHLD() (bool, error) {
	var err error
	if s.dues, err = s.d.HLDsDue(); err != nil {
		return false, err
	}
	for _, h := range s.dues {
		slug := stepSlug(h.File)
		if h.Due != StepDuePlan || s.d.HLDBlocked(h.File) != "" || s.d.HLDPROpen(slug, StepDuePlan) {
			continue
		}
		s.say(stepPlanHLD+" "+slug, "the agreed HLD "+slug+" has not been planned into epics yet: run /plan-hld "+slug)
		return true, nil
	}
	return false, nil
}

// escalated: the first escalated story, with the why its hold, its reset and its impossible block give.
func (s *stepRun) escalated() (bool, error) {
	for _, f := range s.d.Stories() {
		if !s.d.IsEscalated(f) {
			continue
		}
		slug := stepSlug(f)
		when := s.d.ResetAt(slug)
		held, err := s.d.GetFM(f, stepKeyHeldFor)
		if err != nil {
			return false, err
		}
		s.say(stepEscalated+" "+slug, s.escalatedWhy(f, slug, when, held))
		return true, nil
	}
	return false, nil
}

// escalatedWhy is the escalated step's why, in next_step's order of its six cases.
func (s *stepRun) escalatedWhy(f, slug, when, held string) string {
	drop := "swarm.sh drop " + slug + " <reason>, then tell the user why"
	switch {
	case held == stepTopRung:
		return slug + " is held (top-rung): its builder on or above the ladder's top rung drew another findings round, which was not sent (the block names the file); re-scope it, lift the hold with swarm.sh reset " +
			slug + " <reason> and send the findings with swarm.sh tell " + slug + " findings <file>, or close its builder, PR and worktree as its block says and " + drop
	case held != "":
		return slug + " is held (" + held + "): its builder stopped on its goal, which counts nothing; lift the hold with swarm.sh reset " +
			slug + " <reason> to build it again, or " + drop
	case when != "" && s.d.ImpossibleBlock(f):
		return slug + "'s builder called its Done when impossible after its one reset (" + when + "): drop it with " + drop
	case s.d.ImpossibleBlock(f):
		return slug + "'s builder called its Done when impossible: re-scope it and run swarm.sh reset " + slug + " <reason>, or " + drop
	case when != "":
		return slug + " failed on Fable again after its one reset (" + when + "): drop it with " + drop
	}
	return slug + " failed on Fable: re-scope it and run swarm.sh reset " + slug + " <reason>, or " + drop
}

// release: the release arm's step, when it names one. Its held line goes back either way, and what it
// printed before an error is kept, as bash's stdout keeps it.
func (s *stepRun) release() (bool, error) {
	lines, held, err := s.d.Release()
	if held != "" {
		s.res.Held = held
	}
	s.say(lines...)
	return err == nil && len(lines) > 0, err
}

// unblocked: a later epic whose dependencies are done. A failed read stops next.
func (s *stepRun) unblocked() (bool, error) {
	e, err := s.d.UnblockedEpic()
	if err != nil || e == "" {
		return false, err
	}
	s.say(stepPlanEpic+" "+e, "the later epic "+e+"'s dependencies are done; planning is read-only, and its stories wait for approval")
	return true, nil
}

// finish: a planned HLD with no epic left and no finish PR open.
func (s *stepRun) finish() (bool, error) {
	for _, h := range s.dues {
		slug := stepSlug(h.File)
		if h.Due != StepDueFinish || s.d.HLDPROpen(slug, StepDueFinish) {
			continue
		}
		s.say(stepHLD+" "+slug, "the planned HLD "+slug+" has no epics left on the board: run swarm.sh finish "+slug)
		return true, nil
	}
	return false, nil
}

// gate: only the user can move the board. A failed read stops next.
func (s *stepRun) gate() (bool, error) {
	waiting, err := s.d.WaitingOnUser()
	if err != nil {
		return false, err
	}
	waiting = strings.TrimRight(waiting, "\n") // as $( ) cuts it
	if waiting == "" {
		return false, nil
	}
	s.say(stepGate, stepGateWhy)
	s.say(strings.Split(waiting, "\n")...)
	return true, nil
}

// review: a story in review that its review agent merges, with nothing left for the user: the swarm's
// work, not done. Its group's conductor starts the review agent, so the step names it, as conduct names
// an epic with a ready story (the backlog's as --backlog). Before merge_rows left out the PRs the swarm
// merges, the gate listed them as the user's merge. A read that fails names nothing.
func (s *stepRun) review() (bool, error) {
	if s.d.ReviewStories == nil {
		return false, nil
	}
	lines, err := s.d.ReviewStories()
	if err != nil {
		s.errs = append(s.errs, err)
	}
	for _, l := range lines {
		slug, epic := stepRead(l)
		if slug == "" || epic == "" {
			continue
		}
		if epic == stepNoEpic {
			s.say(stepConduct+" "+stepBacklog, slug+" is in review in the backlog, and waits on its review agent, which a conductor starts")
			return true, nil
		}
		s.say(stepConduct+" "+epic, slug+" is in review in the active epic "+epic+", and waits on its review agent, which a conductor starts")
		return true, nil
	}
	return false, nil
}

// heldLeft: the buildable stories and the epics to plan under the lead's hold, once no other arm has a
// step. They are open, so the step is the gate, with a row each, and never done. A failed read stops next.
func (s *stepRun) heldLeft() (bool, error) {
	var epics []string
	if s.d.HeldEpics != nil {
		var err error
		if epics, err = s.d.HeldEpics(); err != nil {
			return false, err
		}
	}
	if len(s.held)+len(epics) == 0 {
		return false, nil
	}
	s.say(stepGate, stepGateWhy)
	for _, slug := range s.held {
		s.say("  held story: " + slug + ", swarm.sh hold --release " + slug + " lets it build")
	}
	for _, slug := range epics {
		s.say("  held epic: " + slug + ", swarm.sh hold --release " + slug + " lets its plan start")
	}
	return true, nil
}

// fm is FM, keeping its error for StepResult.Errs.
func (s *stepRun) fm(file, key string) string {
	v, err := s.d.FM(file, key)
	if err != nil {
		s.errs = append(s.errs, err)
	}
	return v
}

// stepShort is ${sha:0:7}.
func stepShort(sha string) string {
	if len(sha) > stepShortSHA {
		return sha[:stepShortSHA]
	}
	return sha
}

// stepSlug is an item file's slug: its name with one .md cut, as ${f##*/} then ${slug%.md}.
func stepSlug(f string) string {
	return strings.TrimSuffix(f[strings.LastIndexByte(f, '/')+1:], stepSuffix)
}

// stepRead is `read -r a b` on line: its first word, and the rest with the whitespace around it cut.
func stepRead(line string) (first, rest string) {
	line = strings.TrimLeft(line, stepIFS)
	i := strings.IndexAny(line, stepIFS)
	if i < 0 {
		return line, ""
	}
	return line[:i], strings.Trim(line[i:], stepIFS)
}
