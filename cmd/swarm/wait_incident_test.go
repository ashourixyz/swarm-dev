package main

import (
	"bytes"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"
)

// waitIncidentStub is herdr and claude on PATH: herdr lists the agent in the file agent, working in pane
// w1:p7, reads its pane as a prompt and times out each agent wait after a tenth of a second; claude
// lists session sess-i with the status in the file status.
const waitIncidentStub = `#!/usr/bin/env bash
d="$(dirname "$0")"
case "${0##*/} $1 $2" in
  "herdr agent list") echo '{"result":{"agents":[{"name":"'"$(cat "$d/agent")"'","agent_status":"working","pane_id":"w1:p7"}]}}' ;;
  "herdr agent read") echo '> ' ;;
  "herdr agent wait") sleep 0.1; echo '{"error":{"code":"timeout","message":"timed out"}}' >&2; exit 1 ;;
  "claude agents --json") echo '[{"sessionId":"sess-i","status":"'"$(cat "$d/status")"'"}]' ;;
  *) exit 1 ;;
esac
`

// waitIncidentExpired is a session log whose last turn stopped on an expired login.
const waitIncidentExpired = "../../tests/fixtures/login-expired.jsonl"

// Each incident a wait logs carries the agent's role= and its story's slug=:
//   - an expired login and a timeout on a session in a state Claude Code does not name;
//   - a stall of a builder whose name herdr cut at 32 characters, whose slug only the board knows whole.
//
// If the wait logs the cut name for the slug, or drops the agent's fields, a row goes red.
func TestWaitIncidentNamesTheStory(t *testing.T) {
	const long = "story-with-a-name-longer-than-32-chars"
	for _, tc := range []struct {
		name, slug, status, log string
		began                   time.Duration // how long before now the wait began
		args                    []string
		code                    int
		want                    string // the incident: its target, outcome and fields
	}{
		{name: "an expired login", slug: "a", status: "idle", log: waitIncidentExpired, args: []string{"a", "500"},
			want: "a\tw1:p0\tlogin: Login expired ~~ slug=a role=code"},
		{name: "a timeout", slug: "a", status: "blocked", args: []string{"a", "300"}, code: 1,
			want: "a\tw1:p0\twait-timeout: unknown ~~ slug=a role=code activity=none"},
		{name: "a stall under a cut name", slug: long, status: "busy", began: 40 * time.Minute, args: []string{"--stall", long[:32], "3000"}, code: 3,
			want: long[:32] + "\tw1:p0\tstalled: working 40 min with no commit, edit, own work in the session log or PR update; " +
				"longest-running: none named (herdr's process info for its pane could not be read) ~~ slug=" + long + " role=code bg=0 test=0 sign=0"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bin, agent := t.TempDir(), tc.slug[:min(len(tc.slug), 32)]
			writeExecutable(t, bin+"/herdr", waitIncidentStub)
			writeExecutable(t, bin+"/claude", waitIncidentStub)
			tellWrite(t, bin+"/agent", agent)
			tellWrite(t, bin+"/status", tc.status)
			t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
			t.Setenv(waitPaneEnv, "w1:p0") // the pane each events.tsv line names as its writer's

			c := waitTestCall(t, tc.args...)
			p := c.frame.project
			c.frame.settings = []setting{{key: stallMinutesKey, value: "30"}}
			c.frame.env[waitHerdrEnv], c.frame.env[waitEnvStallPoll] = "1", "100"
			c.frame.env[frameEnvStepUpBusy], c.frame.env[frameEnvStepUpPartway] = "5", "4" // the stall's ladder step reads them
			if tc.began != 0 {
				c.frame.env[waitEnvStarted] = strconv.FormatInt(time.Now().Add(-tc.began).Unix(), 10)
			}
			tellWrite(t, p+"/.swarm/state/"+tc.slug, "w1:p7 "+agent+"\n")
			tellWrite(t, p+"/.swarm/agents.tsv", "2026-12-29\tcode\t"+agent+"\tclaude\topus\thigh\tsess-i\n")
			tellWrite(t, p+"/docs/stories/"+tc.slug+".md", "---\nstatus: ready\nkind: code\n---\n\n# s\n")
			if tc.log != "" {
				body, err := os.ReadFile(tc.log)
				tellMust(t, err)
				tellWrite(t, p+"/projects/x/sess-i.jsonl", string(body))
			}
			code := waitOther(c, func(int) {})
			events, _ := os.ReadFile(p + "/.swarm/events.tsv") // none reads as no incident, which fails below
			_, got, _ := strings.Cut(strings.TrimSuffix(string(events), "\n"), "\tincident\t")
			if code != tc.code || got != tc.want {
				t.Errorf("wait %q: exit %d, the incident %q; want %d, %q (stdout %q, stderr %q)", tc.args, code, got, tc.code, tc.want,
					c.stdout.(*bytes.Buffer), c.stderr.(*bytes.Buffer))
			}
		})
	}
}
