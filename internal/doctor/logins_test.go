package doctor

import (
	"slices"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/logins"
)

// If doctor says missing of a login whose check got no answer, ok of one that is bad or was not checked, or
// fails on a provider's login, which nothing can check, this goes red. So does a changed word.
func TestLoginLines(t *testing.T) {
	const (
		ghFine     = "ok: gh login: logged in, checked before each build"
		claudeFine = "ok: Claude login: logged in, checked before each build; a login the server has ended shows only when an agent stops on it"
		notChecked = " login: not checked, since no command checks it without sending its key or token"
	)
	for _, c := range []struct {
		name       string
		provider   string
		gh, claude logins.State
		want       []string
		exit       int
	}{
		{"both fine", "", logins.Fine, logins.Fine, []string{ghFine, claudeFine}, 0},
		{"gh's is bad", "", logins.Bad, logins.Fine,
			[]string{"missing: gh login: it has expired or is missing. Fix: gh auth login", claudeFine}, 1},
		{"gh is offline", "", logins.NotChecked, logins.Fine,
			[]string{"not confirmed: gh login: GitHub did not answer, so it was not checked", claudeFine}, 0},
		{"Claude's is bad", "", logins.Fine, logins.Bad,
			[]string{ghFine, "missing: Claude login: it has expired or is missing. Fix: /login"}, 1},
		{"Claude's was not checked", "", logins.Fine, logins.NotChecked,
			[]string{ghFine, "not confirmed: Claude login: Claude Code did not say whether it is logged in, so it was not checked"}, 0},
		{"on Bedrock", "Bedrock", logins.Fine, logins.NotChecked, []string{ghFine, "ok: Bedrock" + notChecked}, 0},
		{"on Bedrock, gh's is bad", "Bedrock", logins.Bad, logins.NotChecked,
			[]string{"missing: gh login: it has expired or is missing. Fix: gh auth login", "ok: Bedrock" + notChecked}, 1},
	} {
		f := checksReady()
		f.Provider, f.Logins = c.provider, []logins.Checked{{Login: logins.Gh, State: c.gh}}
		if c.provider == "" {
			f.Logins = append(f.Logins, logins.Checked{Login: logins.Claude, State: c.claude})
		}
		results := Checks(f)
		if got := []string{results[5].Line(), results[len(results)-1].Line()}; !slices.Equal(got, c.want) || Exit(results) != c.exit {
			t.Errorf("%s: exit %d and %q; want %d and %q", c.name, Exit(results), got, c.exit, c.want)
		}
	}
}
