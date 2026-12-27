package store

import (
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"testing"
)

// loadUptime is what the real uptime prints as the 1-minute load average, as swarm.sh's sed took it.
func loadUptime(t *testing.T) string {
	t.Helper()
	cmd := exec.Command("uptime")
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("uptime: %v", err)
	}
	m := regexp.MustCompile(`load averages?: *([0-9.]+)`).FindSubmatch(out)
	if m == nil {
		t.Fatalf("uptime printed no load average: %q", out)
	}
	return string(m[1])
}

// TestLoadAverage: this system's load average is the one uptime prints. The kernel works it out every few
// seconds, so a try whose uptime before and after differ says nothing and runs again. If LoadAverage took
// another average, scaled it wrongly or asked for another value, this goes red.
func TestLoadAverage(t *testing.T) {
	if _, err := exec.LookPath("uptime"); err != nil {
		t.Skip("no uptime on PATH to compare with")
	}
	const tries = 10
	for range tries {
		before := loadUptime(t)
		avg, err := Files{}.LoadAverage()
		after := loadUptime(t)
		if err != nil {
			t.Fatalf("LoadAverage() error = %v", err)
		}
		if before != after {
			continue
		}
		if got := fmt.Sprintf("%.2f", avg); got != before {
			t.Errorf("LoadAverage() = %s, and uptime printed %s before and after it", got, before)
		}
		return
	}
	t.Fatalf("uptime's load average changed during each of %d tries", tries)
}

// TestLoadFromProc: /proc/loadavg's first field is the 1-minute load average, and text with no number
// there is an error, never a load of 0. If loadFromProc read another field, or passed a parse failure on
// as 0, a case goes red.
func TestLoadFromProc(t *testing.T) {
	if avg, err := loadFromProc("12.34 5.67 0.89 3/977 12345\n"); err != nil || avg != 12.34 {
		t.Errorf("loadFromProc = %v, %v; want 12.34, nil", avg, err)
	}
	for _, text := range []string{"", "\n", "busy 5.67 0.89 3/977 12345\n"} {
		if avg, err := loadFromProc(text); err == nil {
			t.Errorf("loadFromProc(%q) = %v, nil; want an error", text, avg)
		}
	}
}

// TestLoadFromSysctl: vm.loadavg's first average over its scale, with the scale's last zero byte there or
// dropped as Go's Sysctl drops it. An answer of another size, or a scale of 0, is an error. If
// loadFromSysctl read another average or scale, or took a short answer, a case goes red.
func TestLoadFromSysctl(t *testing.T) {
	// 25.5, 1 and 2 at a scale of 2048, then four bytes of padding and the scale.
	const answer = "\x00\xcc\x00\x00\x00\x08\x00\x00\x00\x10\x00\x00\xff\xff\xff\xff\x00\x08\x00\x00\x00\x00\x00\x00"
	for _, text := range []string{answer, answer[:23]} {
		if avg, err := loadFromSysctl(text); err != nil || avg != 25.5 {
			t.Errorf("loadFromSysctl of %d bytes = %v, %v; want 25.5, nil", len(text), avg, err)
		}
	}
	for _, text := range []string{"", answer[:22], answer + "\x00", answer[:16] + "\x00\x00\x00\x00\x00\x00\x00\x00"} {
		if avg, err := loadFromSysctl(text); err == nil {
			t.Errorf("loadFromSysctl(%q) = %v, nil; want an error", text, avg)
		}
	}
}
