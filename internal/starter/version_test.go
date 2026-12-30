package starter

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/plugin"
)

// versionData holds plugin.json texts, each a case of internal/plugin's Version.
const versionData = "../plugin/testdata"

// If swarm.sh version printed another version than internal/plugin's Version reads, such as a nested one or
// the first of two, or exited 0 with none, a case goes red. It may print none where Version reads one, but
// for the plugin.json this repo ships. SWARMDEV_BIN names no file, so the call ends at the line it prints
// first.
func TestVersionIsThePluginsOwn(t *testing.T) {
	t.Parallel()
	const shipped = "../../.claude-plugin/plugin.json"
	files, err := filepath.Glob(versionData + "/*.json")
	runMust(t, err)
	texts := map[string][]byte{"nested, with a key after it": []byte(`{"a": {"version": "9.9.9", "b": 1}}`)}
	for _, file := range append(files, shipped) {
		text, err := os.ReadFile(file)
		runMust(t, err)
		if json.Valid(text) {
			texts[file] = text
		}
	}
	if len(texts) < 3 || texts[shipped] == nil {
		t.Fatalf("%s or %s holds no valid plugin.json", versionData, shipped)
	}
	for name, text := range texts {
		t.Run(filepath.Base(name), func(t *testing.T) {
			t.Parallel()
			f := newRunFixture(t, "tree")
			runWrite(t, filepath.Join(f.tree, ".claude-plugin/plugin.json"), string(text))
			got := f.swarm(f.env(runBinVar+"="+f.root+"/none"), "version")
			want, ok := plugin.Version(text)
			printed := ok && got.code == 0 && got.stdout == "swarm-dev "+want+"\n"
			if none := got.code != 0 && got.stdout == ""; !printed && (name == shipped || !none) {
				t.Errorf("%+v; Version reads %q, %v", got, want, ok)
			}
			f.noCalls()
		})
	}
}

// If a version that is no plain name reached a gh call, the download's too, this goes red: it would change
// the tag or the path gh is asked for.
func TestVersionOddNeverReachesGh(t *testing.T) {
	t.Parallel()
	for _, version := range []string{"0.31.91/../../x", "0.31.91 --repo=x", "-R", "0.*"} {
		t.Run(version, func(t *testing.T) {
			t.Parallel()
			c := newCopy(t, copyMarket)
			copyWrite(t, filepath.Join(c.root, ".claude-plugin/plugin.json"), `{"version": "`+version+`"}`)
			got := c.swarm("status")
			c.want(got, 1, "", "")
			c.wantLine(got.stderr, version, "reinstall")
			if log := copyRead(t, filepath.Join(c.state, "gh.log")); log != "" || c.goCalls() != "" {
				t.Errorf("gh was called with %q and go with %q, want neither", log, c.goCalls())
			}
		})
	}
}
