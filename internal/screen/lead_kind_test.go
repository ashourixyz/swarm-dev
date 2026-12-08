package screen

import (
	"os"
	"path/filepath"
	"testing"
)

// leadKinds is each tests/fixtures/panes screen and the line prompt_lines' old Python kinds program
// printed for it, run over the fixtures as they are. If someone changes how LeadKind marks the manual
// footer, reads a prompt over it, or names the sleep stop, the screens that show it go red.
var leadKinds = map[string]string{
	"api-error.txt":          KindAPIError,
	"dialog.txt":             KindPrompt,
	"empty-box.txt":          KindNone,
	"framed-dialog.txt":      KindPrompt,
	"login.txt":              KindLogin,
	"lone-rule.txt":          KindAPIError,
	"long-menu.txt":          KindPrompt,
	"manual.txt":             KindManual + ManualMark,
	"mid-command-manual.txt": KindNone + ManualMark,
	"mid-command-todo.txt":   KindNone + ManualMark,
	"mid-command.txt":        KindNone,
	"model-error.txt":        KindAPIError,
	"prompt.txt":             KindPrompt,
	"reply-after-menu.txt":   KindNone,
	"ruled-dialog.txt":       KindManualPrompt + ManualMark,
	"typed-box.txt":          KindNone,
	"usage-dialog.txt":       KindNone,
}

func TestLeadKindFixtures(t *testing.T) {
	files, err := filepath.Glob(filepath.Join(fixturesDir, "*.txt"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no fixtures under %s: %v", fixturesDir, err)
	}
	for _, f := range files {
		want, ok := leadKinds[filepath.Base(f)]
		if !ok {
			t.Errorf("%s has no answer in leadKinds", f)
			continue
		}
		text, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if got := LeadKind(string(text)); got != want {
			t.Errorf("LeadKind(%s) = %q, want %q", filepath.Base(f), got, want)
		}
	}
}

// If someone drops the sleep check, or reads SleepStop anywhere but the turn's stop line, the sleep
// cases go red. The old program gave these answers too.
func TestLeadKindSleep(t *testing.T) {
	cases := []struct{ name, text, want string }{
		{"sleep stop", "⏺ API Error: Request timed out. " + SleepStop + "\n────\n❯ \n────\n", KindSleep},
		{"sleep stop in manual mode", "⏺ API Error: " + SleepStop + ".\n────\n❯ \n────\n  ⏸ manual mode on\n", KindSleep + ManualMark},
		{"sleep named in an earlier reply", "⏺ " + SleepStop + "\n⏺ API Error: Overloaded\n────\n❯ \n────\n", KindAPIError},
		{"sleep words with no API error", "⏺ " + SleepStop + "\n────\n❯ \n────\n", KindNone},
	}
	for _, c := range cases {
		if got := LeadKind(c.text); got != c.want {
			t.Errorf("%s: LeadKind = %q, want %q", c.name, got, c.want)
		}
	}
}
