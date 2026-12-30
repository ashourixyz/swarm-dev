package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// shardVar names the variable that makes TestMain run one shard of this package's tests, as i/N: every
// Nth test from the i-th, so a new test lands in a shard with no list to update. go.yml and macos.yml
// set it: GO_TEST_SHARD=2/4 go test -count=1 ./cmd/swarm.
// It needs -count=1: go test's cache does not see a variable read before m.Run, so without it a second
// shard on one machine passes with the first one's cached result.
const shardVar = "GO_TEST_SHARD"

// shardListed is the -test.list pattern of the names a shard is cut from. A benchmark never runs without -bench.
const shardListed = "^(Test|Example|Fuzz)"

// shardRun limits this run to the shard shardVar names, in place of any -run, and does nothing when it is
// unset. It takes the variable out of the environment first, so no test binary started from here shards
// itself again.
func shardRun() error {
	shard, set := os.LookupEnv(shardVar)
	if !set {
		return nil
	}
	if err := os.Unsetenv(shardVar); err != nil {
		return err
	}
	names, err := shardNames()
	if err != nil {
		return err
	}
	pattern, err := shardPattern(names, shard)
	if err != nil {
		return err
	}
	flag.Parse() // before the Set, or m.Run's own Parse would put a -run back over it
	return flag.Set("test.run", pattern)
}

// shardNames is every name of this test binary a shard can hold, in the order the binary lists them.
func shardNames() ([]string, error) {
	cmd := exec.Command(os.Args[0], "-test.list="+shardListed)
	cmd.Stderr = os.Stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("listing the tests: %w", err)
	}
	return strings.Fields(string(out)), nil
}

// shardPattern is the -run pattern of shard i/N of names. A shard that is not i/N with 1 <= i <= N, and
// one with no test, is an error: an empty pattern would run every test.
func shardPattern(names []string, shard string) (string, error) {
	left, right, _ := strings.Cut(shard, "/")
	i, errI := strconv.Atoi(left)
	n, errN := strconv.Atoi(right)
	if errI != nil || errN != nil || i < 1 || i > n {
		return "", fmt.Errorf("%s=%q is not i/N with 1 <= i <= N", shardVar, shard)
	}
	var picked []string
	for at := i - 1; at < len(names); at += n {
		picked = append(picked, names[at])
	}
	if len(picked) == 0 {
		return "", fmt.Errorf("%s=%s has no test", shardVar, shard)
	}
	return "^(" + strings.Join(picked, "|") + ")$", nil
}

// shardSplit is the names the n shards of names hold together, sorted.
func shardSplit(t *testing.T, names []string, n int) []string {
	t.Helper()
	var got []string
	for i := 1; i <= n; i++ {
		pattern, err := shardPattern(names, fmt.Sprintf("%d/%d", i, n))
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, strings.Split(strings.TrimSuffix(strings.TrimPrefix(pattern, "^("), ")$"), "|")...)
	}
	slices.Sort(got)
	return got
}

// If a shard dropped a name, or two shards held one, this goes red. TestShardRunAlone starts it, and
// TestShardPatternRefuses, in a child, so neither may start a process.
func TestShardPatternSplits(t *testing.T) {
	listed := regexp.MustCompile(shardListed)
	names := slices.DeleteFunc([]string{"TestA", "TestB", "TestC", "TestD", "TestE", "BenchmarkG", "ExampleF", "FuzzH"},
		func(name string) bool { return !listed.MatchString(name) })
	want := []string{"ExampleF", "FuzzH", "TestA", "TestB", "TestC", "TestD", "TestE"}
	if got := shardSplit(t, names, 3); !slices.Equal(got, want) {
		t.Errorf("the 3 shards hold %q; want each test once and no benchmark, %q", got, want)
	}
}

// If a bad shard, or one with no test, gave a pattern in place of an error, this goes red.
func TestShardPatternRefuses(t *testing.T) {
	names := []string{"TestA", "TestB", "TestC", "TestD", "TestE", "ExampleF"}
	for _, shard := range []string{"0/3", "4/3", "x", "1/0", "3", "", "/", "1/3/3", "7/7"} {
		if pattern, err := shardPattern(names, shard); err == nil {
			t.Errorf("shard %q gave the pattern %q; want an error", shard, pattern)
		}
	}
}

// If the shards of this binary's own list, split in 4 as macos.yml and go.yml split it, or in 3, did not hold
// each test once, this goes red.
func TestShardRunRealList(t *testing.T) {
	names, err := shardNames()
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(names, t.Name()) {
		t.Fatalf("the list of %d names lacks %s", len(names), t.Name())
	}
	want := slices.Sorted(slices.Values(names))
	for _, n := range []int{3, 4} {
		if got := shardSplit(t, names, n); !slices.Equal(got, want) {
			t.Errorf("the %d shards hold %d names; want the %d listed, each once", n, len(got), len(want))
		}
	}
}

// If TestMain stopped applying shardVar, took another shard than it names, or ran tests on a bad one,
// this goes red. With N the number of tests, shard i/N is the i-th alone.
func TestShardRunAlone(t *testing.T) {
	names, err := shardNames()
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []string{"TestShardPatternSplits", "TestShardPatternRefuses"} {
		shard := fmt.Sprintf("%d/%d", slices.Index(names, test)+1, len(names))
		if code, ran, out := shardChild(t, shard); code != 0 || !slices.Equal(ran, []string{test}) {
			t.Errorf("shard %s exited %d and ran %q; want exit 0 and %s alone:\n%s", shard, code, ran, test, out)
		}
	}
	shard := fmt.Sprintf("0/%d", len(names))
	if code, ran, out := shardChild(t, shard); code != 2 || len(ran) != 0 || !strings.Contains(out, shardVar) {
		t.Errorf("shard %s exited %d and ran %q; want exit 2, no test and a line that names %s:\n%s", shard, code, ran, shardVar, out)
	}
}

// shardChild runs this test binary with shardVar set to shard, and returns its exit code, the tests it
// started and its output. The -run is what a TestMain that ignores the shard would run: two quick tests,
// not the whole package. The -skip keeps a pattern that matches every test from starting this one again.
func shardChild(t *testing.T, shard string) (code int, ran []string, out string) {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.v", "-test.run=^TestShardPattern", "-test.skip=^TestShardRun", "-test.timeout=2m")
	cmd.Env = append(os.Environ(), shardVar+"="+shard)
	text, err := cmd.CombinedOutput()
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		t.Fatal(err)
	}
	for line := range strings.Lines(string(text)) {
		if name, ok := strings.CutPrefix(line, "=== RUN"); ok {
			ran = append(ran, strings.TrimSpace(name))
		}
	}
	return cmd.ProcessState.ExitCode(), ran, string(text)
}
