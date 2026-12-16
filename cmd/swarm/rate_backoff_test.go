package main

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// rateBackoffReset is a reset far ahead, 2100-01-01T00:00:00Z, so a reading stays live.
const rateBackoffReset = 4102444800

// rateBackoffFrame is a frame whose project is dir.
func rateBackoffFrame(dir string) []string {
	return []string{"PATH=/usr/bin", "SWARMDEV_HOME=" + dir, "SWARMDEV_PROJECT=" + dir, "SWARMDEV_BOARD=" + dir + "/docs",
		"SWARMDEV_DIE_FILE=", "SWARMDEV_FIELDS_FILE="}
}

// rateBackoffBudget writes dir's .swarm/gh-rate as data, or removes it for "".
func rateBackoffBudget(t *testing.T, dir, data string) {
	t.Helper()
	path := filepath.Join(dir, rateBackoffFile)
	if data == "" {
		_ = os.Remove(path)
		return
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
}

// If _rate-backoff judged a budget other than bash's rate_backoff did, printed other than `<times>
// <wait> <said reset>`, said a wait twice for one reset, wrote a file, or took a bad argument, this
// goes red.
func TestRateBackoffEntry(t *testing.T) {
	dir := t.TempDir()
	reset := strconv.Itoa(rateBackoffReset)
	said := "swarm: watch: waiting for GitHub's API budget until 2100-01-01T00:00:00Z, when it resets (50 of 5000 REST calls left)\n"
	for _, c := range []struct {
		name, budget string
		args         []string
		times        string
		waits        bool
		said, stderr string
	}{
		{"no file", "", []string{"watch", "rest", ""}, "1", false, "0", ""},
		{"plenty", "4000 5000 " + reset + "\n", []string{"watch", "rest", ""}, "1", false, "0", ""},
		{"under 20%", "900 5000 " + reset + "\n", []string{"watch"}, "2", false, "0", ""},
		{"under 10%", "400 5000 " + reset + "\n", []string{"watch", "rest"}, "4", false, "0", ""},
		{"a reset passed", "50 5000 1\n", []string{"watch", "rest", ""}, "1", false, "0", ""},
		{"spent, first said", "50 5000 " + reset + "\n", []string{"watch", "rest", ""}, "1", true, reset, said},
		{"spent, said before", "50 5000 " + reset + "\n", []string{"watch", "rest", reset}, "1", true, reset, ""},
		{"graphql judged by its own line", "4000 5000 " + reset + "\ngraphql 400 5000 " + reset + "\n", []string{"watch", "graphql", "0"}, "4", false, "0", ""},
		{"wait --lead reads REST alone", "4000 5000 " + reset + "\ngraphql 50 5000 " + reset + "\n", []string{"wait --lead"}, "1", false, "0", ""},
		{"both, the longer", "900 5000 " + reset + "\ngraphql 400 5000 " + reset + "\n", []string{"watch", "both", ""}, "4", false, "0", ""},
	} {
		rateBackoffBudget(t, dir, c.budget)
		got := runFixture(t, rateBackoffFrame(dir), "", append([]string{"_rate-backoff"}, c.args...)...)
		f := strings.Fields(got.stdout)
		if got.code != 0 || len(f) != 3 || !strings.HasSuffix(got.stdout, "\n") || got.stderr != c.stderr || len(got.writes) != 0 {
			t.Errorf("%s: exit %d, stdout %q, stderr %q, writes %q; want exit 0, three words, stderr %q and no write",
				c.name, got.code, got.stdout, got.stderr, got.writes, c.stderr)
			continue
		}
		wait, _ := strconv.ParseInt(f[1], 10, 64)
		left := int64(rateBackoffReset) - time.Now().Unix()
		if f[0] != c.times || f[2] != c.said || (c.waits && (wait < left || wait > left+10)) || (!c.waits && wait != 0) {
			t.Errorf("%s: printed %q; want times %s, a wait to the reset %v, said %s", c.name, got.stdout, c.times, c.waits, c.said)
		}
	}
	for _, args := range [][]string{{}, {"watch", "rest", "", "x"}, {"watch", "fast"}, {"watch", "rest", "soon"}, {"watch", "rest", "-1"}} {
		got := runFixture(t, rateBackoffFrame(dir), "", append([]string{"_rate-backoff"}, args...)...)
		if got.code != exitUsage || got.stdout != "" || strings.Count(got.stderr, "\n") != 1 {
			t.Errorf("_rate-backoff %q: exit %d, stdout %q, stderr %q; want exit %d and one line", args, got.code, got.stdout, got.stderr, exitUsage)
		}
	}
}
