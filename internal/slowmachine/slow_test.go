package slowmachine

import (
	"slices"
	"testing"
	"time"
)

// ms is n milliseconds.
func ms(n int) time.Duration { return time.Duration(n) * time.Millisecond }

// If Slow took the mean or the longest start, one stalled start would call a fast machine slow; if it
// took the shortest, or counted a start at SlowStart itself as slow, a case here goes red.
func TestSlowTakesTheMedian(t *testing.T) {
	for _, c := range []struct {
		times []time.Duration
		want  bool
	}{
		{[]time.Duration{ms(100), ms(110), ms(2000)}, false},
		{[]time.Duration{ms(40), ms(600), ms(700)}, true},
		{[]time.Duration{ms(500), ms(500), ms(500)}, false},
		{[]time.Duration{ms(400), ms(700)}, true}, // the mean of the two middle ones, 550 ms
		{nil, false},
	} {
		if got := Slow(c.times); got != c.want {
			t.Errorf("Slow(%v) = %v, want %v", c.times, got, c.want)
		}
	}
}

// If Median sorted the caller's slice in place, the caller's order would change: this goes red.
func TestMedianKeepsTheOrder(t *testing.T) {
	times := []time.Duration{ms(900), ms(100), ms(500)}
	if got := Median(times); got != ms(500) {
		t.Errorf("Median = %v, want 500ms", got)
	}
	if want := []time.Duration{ms(900), ms(100), ms(500)}; !slices.Equal(times, want) {
		t.Errorf("Median changed its argument to %v", times)
	}
}

// If Advice gave a fast machine any line but its verdict, or the slow machine's lines, this goes red.
func TestAdviceFast(t *testing.T) {
	got := Advice(Machine{Times: []time.Duration{ms(110), ms(90), ms(120)}, Docker: true, Timeout: 600, Files: []string{"tests/a_test.sh"}})
	if want := []string{"fast"}; !slices.Equal(got, want) {
		t.Errorf("Advice = %q, want %q", got, want)
	}
}

// If Advice dropped the docker verdict or its line, or raised the timeout when docker can run the
// tests, this goes red.
func TestAdviceSlowWithDocker(t *testing.T) {
	got := Advice(Machine{Times: []time.Duration{ms(620), ms(1400), ms(610)}, Docker: true, Timeout: 600, Files: []string{"tests/a_test.sh"}})
	want := []string{"docker", "slow machine: a process start takes 0.62 s", "run make test-docker in place of make test"}
	if !slices.Equal(got, want) {
		t.Errorf("Advice = %q, want %q", got, want)
	}
}

// If Advice raised the timeout by any factor but three, said docker with none, or dropped the files CI
// must gate, this goes red. With no files it names none.
func TestAdviceSlowWithoutDocker(t *testing.T) {
	m := Machine{Times: []time.Duration{ms(1400), ms(1500), ms(1300)}, Timeout: 600, Files: []string{"tests/a_test.sh", "tests/b_test.sh"}}
	want := []string{
		"timeout 1800",
		"slow machine: a process start takes 1.40 s",
		"run make test with TEST_FILE_TIMEOUT=1800, 3 times 600",
		"let CI gate: tests/a_test.sh tests/b_test.sh",
	}
	if got := Advice(m); !slices.Equal(got, want) {
		t.Errorf("Advice = %q, want %q", got, want)
	}
	m.Files = nil
	if got := Advice(m); !slices.Equal(got, want[:3]) {
		t.Errorf("Advice with no files = %q, want %q", got, want[:3])
	}
}
