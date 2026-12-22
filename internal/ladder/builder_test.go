package ladder

import (
	"strings"
	"testing"
)

// agentsLine is one agents.tsv line, as record_agent writes it.
func agentsLine(name, model string) string {
	return "2026-12-16\tcode\t" + name + "\tclaude\t" + model + "\thigh\tsid-" + name + "\n"
}

// The cases below are what bash's builder_model printed over the same agents.tsv text, run with
// AGENT_NAME_MAX=32 as bin/swarm.sh sets it. If BuilderModel takes a name's first line, answers for
// another name's line, does not cut a long slug's agent name, or reads an empty last model as an earlier
// one, this goes red.
func TestBuilderModelAsBashPrinted(t *testing.T) {
	long := "bm-long-slug-aaaaaaaaaaaaaaaaaaaaaaaa-one"
	cut := long[:32]
	agents := agentsLine("bm-one", "sonnet") + agentsLine("bm-one", "haiku") + agentsLine("bm-one", "opus") +
		agentsLine("bm-other", "fable") + agentsLine(long, "wrong") + agentsLine(cut, "fable") +
		agentsLine("bm-empty", "opus") + agentsLine("bm-empty", "") + agentsLine("bm-upper", "sonnet") +
		"short\tline\n" + "2026-12-16\tcode\tbm-short\n"
	for _, c := range []struct{ name, slug, want string }{
		{"the last line of several wins", "bm-one", "opus"},
		{"another agent's line after them is no match", "bm-other", "fable"},
		{"an agent name cut at 32 characters", long, "fable"},
		{"a sibling sharing those 32 characters", long[:35] + "two", "fable"},
		{"an empty model on the last line", "bm-empty", ""},
		{"an upper-case slug", "BM-UPPER", "sonnet"},
		{"a line cut short before its model", "bm-short", ""},
		{"no line", "bm-none", ""},
	} {
		if got := BuilderModel(agents, c.slug, 32); got != c.want {
			t.Errorf("%s: BuilderModel(%q) = %q, want %q", c.name, c.slug, got, c.want)
		}
	}
	if got := BuilderModel("", "bm-one", 32); got != "" {
		t.Errorf("BuilderModel over no agents.tsv = %q, want empty", got)
	}
	if got := BuilderModel(strings.TrimSuffix(agentsLine("bm-one", "opus"), "\n"), "bm-one", 32); got != "opus" {
		t.Errorf("BuilderModel over a last line with no newline = %q, want opus", got)
	}
}
