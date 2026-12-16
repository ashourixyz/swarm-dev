package main

import (
	"os"
	"testing"
	"time"
)

const boundEnvTestName = "BOUND_ENV_TEST_WAIT"

// TestBoundEnv holds boundEnv to within's reading of its seconds. Each want is what
// perl -e 'my $t = shift; $t = 1 if $t < 1; print $t' -- <value> printed, as Time::HiRes::alarm
// takes it: 2x is 2, 1e1 is 10 and ' 4' is 4.
func TestBoundEnv(t *testing.T) {
	def := 7 * time.Second
	cases := []struct {
		value string
		want  time.Duration
	}{
		{"0", time.Second},
		{"0.5", time.Second},
		{"1.5", 1500 * time.Millisecond},
		{"60", time.Minute},
		{"2x", 2 * time.Second},
		{"x", time.Second},
		{"-3", time.Second},
		{"1e1", 10 * time.Second},
		{" 4", 4 * time.Second},
		{"", def},
	}
	for _, c := range cases {
		t.Setenv(boundEnvTestName, c.value)
		if got := boundEnv(boundEnvTestName, def); got != c.want {
			t.Errorf("boundEnv with %s=%q: got %v, want %v", boundEnvTestName, c.value, got, c.want)
		}
	}
}

func TestBoundEnvUnset(t *testing.T) {
	t.Setenv(boundEnvTestName, "") // restores the variable after the test
	if err := os.Unsetenv(boundEnvTestName); err != nil {
		t.Fatal(err)
	}
	if got := boundEnv(boundEnvTestName, 7*time.Second); got != 7*time.Second {
		t.Errorf("boundEnv with %s unset: got %v, want the default 7s", boundEnvTestName, got)
	}
}
