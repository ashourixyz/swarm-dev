package main

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/clock"
)

// If the usage step hands its estimate another projects folder, reading file, percent, gap or state folder
// than the project's, the lead is warned of a share no log shows, or never: this goes red. internal/usage's
// tests hold the estimate itself.
func TestLeadWaitUsageLine(t *testing.T) {
	f := newLeadWaitTestFix(t)
	now := clock.Real().UTC()
	turn := func(ago time.Duration, id, model string) string {
		return fmt.Sprintf(`{"timestamp":"%s","type":"assistant","message":{"id":"%s","model":"%s","usage":{"input_tokens":1000000,"output_tokens":0}}}`+"\n",
			now.Add(-ago).Format("2006-01-02T15:04:05.000Z"), id, model)
	}
	// 4 USD on Opus and 10 on Fable before the reading, and 4 more on Opus since: Opus weighs (30 - 0.8 x 10) / 4.
	nextTestWrite(t, f.root+"/claude/-proj/s1.jsonl", turn(90*time.Minute, "o1", "claude-opus-5-5")+
		turn(80*time.Minute, "f1", "claude-fable-5-2")+turn(30*time.Minute, "o2", "claude-opus-5-5"))
	read, resets := now.Add(-time.Hour), now.Add(3*24*time.Hour)
	const minute = "2006-01-02T15:04"
	nextTestWrite(t, f.path(".swarm/usage-reading"), read.Format(minute)+"Z "+resets.Format(minute)+"Z 30 20\n")
	want := "usage: estimate 52% of the week from " + resets.AddDate(0, 0, -7).Format(time.DateOnly) +
		" and 20% of Fable's own limit, at or past usage_warn_percent 25 (calibrated " + read.Format(minute) +
		"+00:00; /usage is the truth), exit: check /usage, as nothing stops on this\n"
	poll := func(every string) (string, string) {
		w, _, _, errs := f.deps(t, nil, envCfgPrefix+leadWaitUsageKey+"=25", leadEnvUsageEvery+"="+every)
		return w.usage(), errs.String()
	}
	if line, errs := poll("600"); line != want || errs != "" {
		t.Errorf("the usage step gave %q, stderr %q; want %q", line, errs, want)
	}
	if line, errs := poll("600"); line != "" || errs != "" {
		t.Errorf("a second poll inside the gap gave %q, stderr %q; want nothing", line, errs)
	}
	if line, errs := poll("0"); line != want || errs != "" {
		t.Errorf("a poll with no gap gave %q, stderr %q; want %q", line, errs, want)
	}
	nextTestWrite(t, f.path(".swarm/usage-reading"), "30 20\n")
	if _, errs := poll("0"); !strings.HasPrefix(errs, "swarm: warning: "+f.path(".swarm/usage-reading")+":1: ") {
		t.Errorf("a malformed reading: stderr %q; want its warning, naming the line", errs)
	}
}
