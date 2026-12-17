package main

import (
	"crypto/rand"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/agentenv"
)

// The argument counts of _agent-args' two forms, the kind word included.
const (
	agentArgsClaudeArgs = 5 // claude <name> <role> <model> <effort>
	agentArgsCodexArgs  = 4 // codex <out-dir> <root> <distrusted>
)

// agentArgsSubagentSetting is the setting a builder's subagents run on.
const agentArgsSubagentSetting = "builder_subagent_model"

// agentArgsPinVar names the seam a test sets to give every Claude start one session id, as the
// fixtures' python3 stub gave bash's uuid4 one. Only tests set it.
const agentArgsPinVar = "SWARM_SESSION_PIN"

// agentArgsUUIDRE is a session id's form: a UUID in lower case, as python3's str(uuid.uuid4()) wrote
// it. A pin of another form, which could name a file outside RESUME_DIR, is refused.
var agentArgsUUIDRE = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// The marks before each line of _agent-args claude's output, naming the section it is in.
const (
	agentArgsSessionMark = "session "
	agentArgsFlagMark    = "flag "
	agentArgsResumeMark  = "resume "
)

func init() {
	// bash's start_agent (bin/lib/agents.sh) runs it in place of the python3 that minted a Claude
	// agent's session id and wrote its --settings, and of the arrays it built its flags and a codex's
	// sandbox in.
	register("_agent-args", entry{needsFrame: true, run: agentArgs})
}

// agentArgs is the _agent-args entry, in two forms, each run once per start by bash's start_agent:
//   - `claude <name> <role> <model> <effort>` mints a session id (agentArgsUUID, or agentArgsPinVar's
//     value when a test sets it, refused unless agentArgsUUIDRE matches it) and prints it after
//     agentArgsSessionMark, then each of agentenv.ClaudeFlags' words after agentArgsFlagMark, then each
//     of agentenv.ResumeArgv's (under the frame's RESUME_DIR) after agentArgsResumeMark, one a line.
//     The flags take the builder_subagent_model setting and the frame's BUILDER_ROLES.
//   - `codex <out-dir> <root> <distrusted>` prints agentenv.CodexArgs' words one a line: <out-dir> is
//     codex_out_dir's answer, <root> the repo the codex starts in, and <distrusted> 1 when
//     codex_distrusts says codex's config marks <root> untrusted, else 0.
//
// A word that holds a newline would split into two lines, so then it prints nothing and exits 1,
// naming the word. It writes nothing. With another form or argument count, or a <distrusted> that is
// neither 0 nor 1, it exits exitUsage with one line; with no RESUME_DIR in the frame, or a pin that is
// no UUID, it exits 1.
func agentArgs(c *call) int {
	var lines []string
	switch {
	case len(c.args) == agentArgsClaudeArgs && c.args[0] == "claude":
		resumeDir, err := c.frame.resumeDir()
		if err != nil {
			return c.die(1, "_agent-args: "+err.Error())
		}
		session := c.frame.env[agentArgsPinVar]
		if session == "" {
			session = agentArgsUUID()
		} else if !agentArgsUUIDRE.MatchString(session) {
			return c.die(1, "_agent-args: "+agentArgsPinVar+" is "+strconv.Quote(session)+", not a UUID in lower case")
		}
		lines = agentArgsClaude(c.args[1:], session, resumeDir, c.frame)
	case len(c.args) == agentArgsCodexArgs && c.args[0] == "codex" && (c.args[3] == "0" || c.args[3] == "1"):
		lines = agentenv.CodexArgs(c.args[1], c.args[2], c.args[3] == "1")
	default:
		return c.die(exitUsage, "_agent-args takes claude <name> <role> <model> <effort>, or codex <out-dir> <root> <0|1>, and was given "+
			strconv.Quote(strings.Join(c.args, " ")))
	}
	for _, l := range lines {
		if strings.Contains(l, "\n") {
			return c.die(1, "_agent-args: "+strconv.Quote(l)+" holds a newline, which one line of its output cannot carry")
		}
	}
	if _, err := c.stdout.Write([]byte(strings.Join(lines, "\n") + "\n")); err != nil {
		return c.die(1, "_agent-args: writing the args: "+err.Error())
	}
	return 0
}

// agentArgsClaude is _agent-args claude's lines for <name> <role> <model> <effort> and session, under
// resumeDir.
func agentArgsClaude(args []string, session, resumeDir string, f frame) []string {
	flags := agentenv.ClaudeFlags(agentenv.Claude{Name: args[0], Role: args[1], Model: args[2], Effort: args[3],
		SubagentModel: f.setting(agentArgsSubagentSetting), BuilderRoles: strings.Fields(f.builderRoles)})
	lines := []string{agentArgsSessionMark + session}
	for _, w := range flags {
		lines = append(lines, agentArgsFlagMark+w)
	}
	for _, w := range agentenv.ResumeArgv(resumeDir, session, flags) {
		lines = append(lines, agentArgsResumeMark+w)
	}
	return lines
}

// agentArgsUUID is a random (version 4) UUID in lower case, as python3's str(uuid.uuid4()) gave it.
// crypto/rand's Read never fails: past an error from the system it ends the process.
func agentArgsUUID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}
