package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// If swarm.sh hold logs a hold it refused, exits with another code for one, or logs a conductor's, a
// lead's or a release's line with another outcome, this goes red. Story r is ready, b blocked, c
// ready with its PR closed unmerged, and h under a lead hold.
func TestHoldPublicLogsOnlyWhatItTook(t *testing.T) {
	const why = "touches docs/x.md with #432"
	for _, tc := range []struct {
		name string
		args []string
		code int
		want string // the hold line it logs, target and outcome; "" for none
	}{
		{"a conductor's hold", []string{"r", "touches docs/x.md", "with #432"}, 0, "r ok (" + why + ")"},
		{"a story not on the board", []string{"gone", why}, 1, ""},
		{"a blocked story", []string{"b", why}, 1, ""},
		{"no reason", []string{"r", "  "}, 1, ""},
		{"a story whose PR was closed unmerged", []string{"c", why}, 1, ""},
		{"a lead hold", []string{"--lead", "r", "waits for the epic"}, 0, "r lead (waits for the epic)"},
		{"a lead hold on a bad slug", []string{"--lead", "../r", why}, 3, ""},
		{"a lead hold on a story not on the board", []string{"--lead", "gone", why}, 3, ""},
		{"a lead hold with a blank why", []string{"--lead", "r", "  "}, 3, ""},
		{"a release", []string{"--release", "h"}, 0, "h released"},
		{"a release of a story not held", []string{"--release", "r"}, 4, ""},
		{"a release of two stories", []string{"--release", "h", "r"}, 1, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			proj := t.TempDir()
			for slug, status := range map[string]string{"r": "ready", "b": "blocked", "c": "ready", "h": "ready"} {
				holdTestWrite(t, proj+"/docs/stories/"+slug+".md", "---\nstatus: "+status+"\nkind: code\n---\n# "+slug+"\n")
			}
			log := proj + "/.swarm/events.tsv"
			before := "2026-10-24T00:00:00Z\treconcile\tc\t-\tok (reopened)\n2026-10-24T00:00:00Z\thold\th\t-\tlead (the design)\n"
			holdTestWrite(t, log, before)
			var out, errs bytes.Buffer
			code := holdPublicCmd(&call{args: tc.args, stdout: &out, stderr: &errs, store: store.Files{},
				frame: frame{home: t.TempDir(), project: proj, board: proj + "/docs", eventsLog: log}})
			if code != tc.code || (errs.Len() != 0) != (tc.code != 0) {
				t.Errorf("hold %q exited %d, stdout %q, stderr %q; want %d, and a line on stderr only for a refusal", tc.args, code, out.String(), errs.String(), tc.code)
			}
			data, err := os.ReadFile(log)
			if err != nil {
				t.Fatal(err)
			}
			added, kept := strings.CutPrefix(string(data), before)
			got := ""
			if cols := strings.Split(strings.TrimSuffix(added, "\n"), "\t"); len(cols) == 5 && cols[1] == "hold" {
				outcome, _, _ := strings.Cut(cols[4], " ~~ ")
				got = cols[2] + " " + outcome
			}
			if !kept || got != tc.want || (tc.want == "") != (added == "") {
				t.Errorf("hold %q logged %q; want one hold line %q", tc.args, added, tc.want)
			}
		})
	}
}

func holdTestWrite(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}
