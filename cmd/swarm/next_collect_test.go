package main

import (
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// TestNextCollectLongEpicsConductor: herdr holds an agent's name cut at 32 characters, so a long epic's
// conductor runs under a name that is not its epic's. With no brief of it in .swarm/briefs, next and
// status still find the report it wrote under the whole slug: next's front line names it, next's step is
// `collect <cut name>`, and so is status's. If either looked the report up under the cut name, it would
// find none and wait for good: this goes red.
func TestNextCollectLongEpicsConductor(t *testing.T) {
	const long, cut = "claude-security-everywhere", "conduct-claude-security-everywhe"
	fx := statusTestSetup(t, true, "120")
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	report := fx.proj + "/.swarm/conduct-" + long + ".report.md"
	nextArmsWrite(t, fx.proj+"/docs/epics/"+long+".md", "---\nstatus: active\n---\n\n# "+long+"\n")
	nextArmsWrite(t, fx.proj+"/docs/stories/s1.md", "---\nstatus: ready\nkind: code\nepic: "+long+"\n---\n\n# s1\n")
	nextArmsWrite(t, fx.proj+"/.swarm/state/"+long, "w:p7 "+cut+"\n")
	nextArmsWrite(t, fx.root+"/agents.json", `{"result":{"agents":[{"name":"`+cut+`","agent_status":"working","pane_id":"w:p7"}]}}`)
	nextArmsWrite(t, report, "report\n")
	if err := os.Remove(fx.proj + "/.swarm/briefs/s1.step-up"); err != nil {
		t.Fatal(err)
	}

	lines := nextAfterRun(t, fx.nextArmsFx)
	front := regexp.MustCompile(`^idle: conductor ` + cut + ` has reported \([^)]*\), exit: read ` + regexp.QuoteMeta(report) +
		` and relay it, then swarm\.sh close ` + cut + `$`)
	if len(lines) < 2 || !front.MatchString(lines[0]) || lines[1] != "collect "+cut {
		t.Errorf("next's lines %q; want the front line %s, then collect %s", lines, front, cut)
	}
	if out := fx.run(t).out; !slices.Contains(strings.Split(out, "\n"), "  collect "+cut) {
		t.Errorf("status printed\n%s\nwant the line %q", out, "  collect "+cut)
	}
}
