package outsidejob

import (
	"slices"
	"testing"
)

// If JobVar undid an escape wrongly, or took a variable set empty for one not set, this goes red.
func TestJobVarReadsBackFiles(t *testing.T) {
	const list = `/h/$$a %b "c" \ &amp; <d>`
	env := map[string]string{"HOME": "/h", "PATH": "/bin", "SWARM_PROJECTS": list, "DISPLAY": ""}
	for _, mac := range []bool{true, false} {
		files, err := Files(mac, lookup(env), testID, testRecord)
		must(t, err)
		for _, name := range []string{"SWARM_PROJECTS", "DISPLAY", "GH_CONFIG_DIR"} {
			want, wantSet := env[name]
			if got, set := JobVar(mac, files[0].Text, name); got != want || set != wantSet {
				t.Errorf("mac %v: JobVar(%s) = %q, %v; want %q, %v", mac, name, got, set, want, wantSet)
			}
		}
	}
}

// If JobArgs undid an escape wrongly, or read a file that runs something else, this goes red. Each value
// holds what a plist or a unit escapes.
func TestJobArgsReadsBackFiles(t *testing.T) {
	const record = `/r/$x ${y} %z "\ &amp; <d>`
	env := map[string]string{"HOME": `/h/$$a %b "c" \ &<d>`, "PATH": "/bin"}
	want := []string{Program(env["HOME"]), RunCommand, testID, record}
	for _, mac := range []bool{true, false} {
		files, err := Files(mac, lookup(env), testID, record)
		must(t, err)
		if got, ok := JobArgs(mac, files[0].Text); !ok || !slices.Equal(got, want) {
			t.Errorf("mac %v: JobArgs = %q, %v; want %q", mac, got, ok, want)
		}
	}
	for text, mac := range map[string]bool{
		"": false, "no job\n": true, `ExecStart="/p" "_other" "id" "/r"` + "\n": false, `ExecStart="/p" "_outside-run" "id"` + "\n": false,
		"<plist><dict><array><string>/p</string></array></dict></plist>": true,
	} {
		if got, ok := JobArgs(mac, text); ok {
			t.Errorf("mac %v: JobArgs(%q) = %q, want none", mac, text, got)
		}
	}
}
