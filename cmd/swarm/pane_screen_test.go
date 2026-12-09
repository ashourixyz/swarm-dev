package main

import (
	"strconv"
	"testing"
)

// The screens the entry tests read: the live usage-limit dialog, Claude Code waiting out the limit,
// a clear input box and one with text typed in it.
const (
	paneDialog   = "⏺ Working.\n\n────\n  Usage limit reached\n\n  ❯ 1. Stop and wait for limit to reset\n    2. Wait here, then continue automatically\n"
	paneWaiting  = "⏺ Working on it.\n\n⚠ Usage limit reached · limit resets 3pm\n  Continuing shortly\n"
	paneClearBox = "⏺ Done.\n────\n❯ \n────\n"
	paneTyped    = "⏺ Done.\n────\n❯ carry on\n────\n"
)

// If _usage-limit prints another line for the dialog or the waiting line (a trailing space after
// waiting, say), prints or exits 0 on a screen with no limit, or takes an argument, this goes red.
// usage_state's callers read its line by prefix, so the diff fixtures alone would not catch it.
func TestUsageLimitEntry(t *testing.T) {
	cases := []struct {
		name, stdin, stdout string
		code                int
	}{
		{"the live dialog", paneDialog, "dialog 2\n", 0},
		{"the waiting line", paneWaiting, "waiting\n", 0},
		{"a clear box", paneClearBox, "", usageLimitNone},
		{"an empty screen", "", "", usageLimitNone},
	}
	for _, c := range cases {
		got := runFixture(t, nil, c.stdin, "_usage-limit")
		if got.code != c.code || got.stdout != c.stdout || got.stderr != "" {
			t.Errorf("_usage-limit on %s: code %d, stdout %q, stderr %q; want %d, %q and nothing", c.name,
				got.code, got.stdout, got.stderr, c.code, c.stdout)
		}
	}
	got := runFixture(t, nil, paneDialog, "_usage-limit", "w:9")
	// Written out here, not taken from pane_screen.go, so a change there goes red.
	if line := "swarm: _usage-limit takes no argument, and was given 1\n"; got.code != exitUsage || got.stdout != "" || got.stderr != line {
		t.Errorf("_usage-limit w:9: code %d, stdout %q, stderr %q; want %d, nothing, %q", got.code, got.stdout,
			got.stderr, exitUsage, line)
	}
}

// If _pane-clear prints anything or fails on a clear box, drops "its pane shows" from a refusal,
// exits 0 on a screen that is not clear, or takes an argument, this goes red.
func TestPaneClearEntry(t *testing.T) {
	cases := []struct {
		name, stdin, stdout string
		code                int
	}{
		{"a clear box", paneClearBox, "", 0},
		{"text typed in the box", paneTyped, "its pane shows text in the input box\n", paneNotClear},
		{"the usage-limit dialog", paneDialog, "its pane shows no input box\n", paneNotClear},
	}
	for _, c := range cases {
		got := runFixture(t, nil, c.stdin, "_pane-clear")
		if got.code != c.code || got.stdout != c.stdout || got.stderr != "" {
			t.Errorf("_pane-clear on %s: code %d, stdout %q, stderr %q; want %d, %q and nothing", c.name,
				got.code, got.stdout, got.stderr, c.code, c.stdout)
		}
	}
	for _, args := range [][]string{{"w:9"}, {"w:9", "x"}} {
		got := runFixture(t, nil, paneClearBox, append([]string{"_pane-clear"}, args...)...)
		line := "swarm: _pane-clear takes no argument, and was given " + strconv.Itoa(len(args)) + "\n"
		if got.code != exitUsage || got.stdout != "" || got.stderr != line {
			t.Errorf("_pane-clear %q: code %d, stdout %q, stderr %q; want %d, nothing, %q", args, got.code,
				got.stdout, got.stderr, exitUsage, line)
		}
	}
}
