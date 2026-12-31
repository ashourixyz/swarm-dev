package leadlines

import "testing"

func TestNoAgent(t *testing.T) {
	list := func(panes ...string) []byte {
		s := `{"result":{"agents":[`
		for i, p := range panes {
			if i > 0 {
				s += ","
			}
			s += `{"pane_id":"` + p + `"}`
		}
		return []byte(s + `]}}`)
	}
	own := []string{"p1", "p2"}
	for _, c := range []struct {
		name string
		list []byte
		want bool
	}{
		{"none", list(), true},
		{"the lead and another project's agent", list("p1", "other"), true},
		{"an own agent beside the lead", list("p1", "p2"), false},
		{"a list it cannot read", []byte("not json"), false},
	} {
		if got := NoAgent(c.list, own, "p1"); got != c.want {
			t.Errorf("%s: NoAgent = %v, want %v", c.name, got, c.want)
		}
	}
}
