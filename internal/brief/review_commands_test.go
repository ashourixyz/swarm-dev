package brief

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"testing"
)

// reviewCommandsRun runs with sh the one backquoted command of a review brief that holds words, as
// the brief writes it, over the project it names, with bin first on PATH. files is the project's, by path.
func reviewCommandsRun(t *testing.T, words, bin string, files map[string]string) string {
	t.Helper()
	in := reviewTestIn(t, "", nil)
	for name, text := range files {
		path := filepath.Join(in.Frame.Project, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	text, _ := ReviewBrief(in)
	var got []string
	for _, m := range regexp.MustCompile("`[^`]+`").FindAllString(text, -1) {
		if m = strings.Trim(m, "`"); strings.Contains(m, words) {
			got = append(got, m)
		}
	}
	if len(got) != 1 {
		t.Fatalf("the brief has the commands %q that hold %q, want one", got, words)
	}
	cmd := exec.Command("sh", "-c", got[0])
	cmd.Env = append(os.Environ(), "PATH="+bin+":"+os.Getenv("PATH"), "Q="+in.Frame.Project+"/.swarm/tells")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Errorf("%s: %v: %s", got[0], err, out)
	}
	return strings.Join(strings.Fields(string(out)), " ")
}

// The finding rule's command names the kinds to reuse. If it listed a kind only ever declined or filed,
// dropped a row from before rows had an outcome, or failed with no log yet, this goes red.
func TestReviewCommandsKinds(t *testing.T) {
	log := "d\tfixed-kind\tp\tx\tfixed\tcodex\n" + "d\tdeclined-kind\tp\tx\tdeclined\tcodex\tnit\n" + "d\told-kind\tp\tx\n" +
		"d\tescaped-kind\tp\tx\tescaped\tescaped\n" + "d\tfiled-kind\tp\tx\tfiled\tcodex\n"
	for _, c := range []struct {
		name, want string
		files      map[string]string
	}{
		{"a log", "escaped-kind fixed-kind old-kind", map[string]string{".swarm/findings.tsv": log}},
		{"no log", "", nil},
	} {
		if got := reviewCommandsRun(t, "| sort -u", "", c.files); got != c.want {
			t.Errorf("%s: the kinds are %q, want %q", c.name, got, c.want)
		}
	}
}

// The delivery wait lists the queue while the check renames its mark. This ls claims the mark before it
// lists, and drops it once the wait has slept: a wait that looked for each name the shell had read
// would find neither name and end with the tell still on its way, red here.
func TestReviewCommandsDeliveryWait(t *testing.T) {
	bin := t.TempDir()
	for name, body := range map[string]string{
		"ls": `if [ -e "$Q/s1.findings.sending.7.7" ]; then mv "$Q/s1.findings.sending.7.7" "$Q/s1.findings.claimed.7.7"
elif [ -e "$Q/../slept" ]; then rm -f "$Q/s1.findings.claimed.7.7"; fi
exec /bin/ls "$@"`,
		"sleep": `: > "$Q/../slept"`,
	} {
		syscall.ForkLock.RLock()
		err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"+body+"\n"), 0o755)
		syscall.ForkLock.RUnlock()
		if err != nil {
			t.Fatal(err)
		}
	}
	got := reviewCommandsRun(t, "for i in ", bin, map[string]string{".swarm/tells/s1.findings.sent": "", ".swarm/tells/s1.findings.sending.7.7": ""})
	if got != "s1.findings.sent" {
		t.Errorf("the delivery wait ended listing %q, want the sent mark alone", got)
	}
}
