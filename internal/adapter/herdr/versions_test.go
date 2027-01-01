package herdr

import (
	"context"
	"errors"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// If HerdrVersion or ClaudeVersion read stderr too, a warning there would join the version text, and
// require_claude's die would quote it, where bash dropped it with 2>/dev/null. If either sent other
// arguments, the stub would print nothing.
func TestVersionsReadStdoutAlone(t *testing.T) {
	for _, c := range []struct {
		name string
		read func() (string, error)
	}{
		{"herdr", func() (string, error) { return Runner{}.HerdrVersion(runBound) }},
		{"claude", func() (string, error) { return Runner{}.ClaudeVersion(runBound) }},
	} {
		t.Run(c.name, func(t *testing.T) {
			stub(t, c.name, `[ "$*" = --version ] && echo "1.2.3"; echo warn >&2`)
			got, err := c.read()
			if err != nil || got != "1.2.3\n" {
				t.Errorf("%s --version = %q, %v; want %q and no error", c.name, got, err, "1.2.3\n")
			}
		})
	}
}

// If HerdrVersion or ClaudeVersion ran without its bound, a program that never answers would hang every
// agent start; the cut must read as context.DeadlineExceeded, so the check can say so.
func TestVersionsCutAtBound(t *testing.T) {
	for _, c := range []struct {
		name string
		read func() (string, error)
	}{
		{"herdr", func() (string, error) { return Runner{}.HerdrVersion(cutBound) }},
		{"claude", func() (string, error) { return Runner{}.ClaudeVersion(cutBound) }},
	} {
		t.Run(c.name, func(t *testing.T) {
			stub(t, c.name, "exec sleep "+sleepSecs)
			timed(t, c.name+" --version", func() {
				if _, err := c.read(); !errors.Is(err, context.DeadlineExceeded) {
					t.Errorf("%s --version past its bound: %v; want a cut", c.name, err)
				}
			})
		})
	}
}

// If ClaudeVersion ran with no claude on PATH, require_claude could not tell a missing Claude Code
// from a failed one, and would say the wrong thing.
func TestVersionsClaudeNotOnPath(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	if got, err := (Runner{}).ClaudeVersion(runBound); !errors.Is(err, iface.ErrNotOnPath) || got != "" {
		t.Errorf("ClaudeVersion() with no claude = %q, %v; want ErrNotOnPath", got, err)
	}
}

// If ClaudeAgentsWithin mixed the streams or lost the exit, require_listed could not name the first
// error line; if it ran past its bound, a claude that never answers would hang the start.
func TestVersionsClaudeAgentsWithin(t *testing.T) {
	stub(t, "claude", `[ "$*" = "agents --json" ] && echo '[]'; echo 'bad' >&2; exit 4`)
	got := Runner{}.ClaudeAgentsWithin(runBound)
	if got.Stdout != "[]\n" || got.Stderr != "bad\n" || got.Exit != 4 {
		t.Errorf("ClaudeAgentsWithin() = %+v; want [] on stdout, bad on stderr, exit 4", got)
	}
	stub(t, "claude", "exec sleep "+sleepSecs)
	timed(t, "ClaudeAgentsWithin", func() {
		if got := (Runner{}).ClaudeAgentsWithin(cutBound); !errors.Is(got.Err, context.DeadlineExceeded) || got.Exit != -1 {
			t.Errorf("ClaudeAgentsWithin() past its bound = %+v; want a cut", got)
		}
	})
}

// If ClaudeLogin sent other arguments, ran in this process's environment or dropped the exit, a login check
// would read another answer than the agent's; if it ran past its bound, a start would hang on it.
func TestVersionsClaudeLogin(t *testing.T) {
	t.Setenv("LOGIN_KEPT", "yes")
	stub(t, "claude", `echo "$* given=${LOGIN_GIVEN-unset} kept=${LOGIN_KEPT-unset}"; exit 1`)
	for given, env := range map[string][]string{"1": {"LOGIN_GIVEN=1"}, "unset": nil} {
		want := "auth status --json given=" + given + " kept=unset\n"
		if got := (Runner{}).ClaudeLogin(env, runBound); got.Stdout != want || got.Exit != 1 {
			t.Errorf("ClaudeLogin(%q) = %+v; want %q and exit 1", env, got, want)
		}
	}
	stub(t, "claude", "exec /bin/sleep "+sleepSecs)
	timed(t, "ClaudeLogin", func() {
		if got := (Runner{}).ClaudeLogin(nil, cutBound); !errors.Is(got.Err, context.DeadlineExceeded) || got.Exit != -1 {
			t.Errorf("ClaudeLogin() past its bound = %+v; want a cut", got)
		}
	})
}
