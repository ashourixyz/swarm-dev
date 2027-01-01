package doctor

import "github.com/redscaresu/swarm-dev/internal/logins"

// loginFine is the detail of a login that works, and loginBad of one that does not.
const (
	loginFine = "logged in, checked before each build"
	loginBad  = "it has expired or is missing"
)

// checkGhAuth is the line on gh's login.
func checkGhAuth(f Found) Result {
	if !f.Gh {
		return missing("gh login", "gh is not on PATH, so its login cannot be read", "install gh, then run "+logins.Gh.Exit())
	}
	return f.login(logins.Gh, loginFine, "GitHub did not answer, so it was not checked")
}

// checkProviderLogin is the line on the login this session's agents run Claude on. A provider's fails
// nothing, as a check would have to send its key or token.
func checkProviderLogin(f Found) Result {
	switch {
	case f.Provider != "":
		return ok(f.Provider+" login", "not checked, since no command checks it without sending its key or token")
	case !f.Claude:
		return missing("Claude login", "claude is not on PATH, so its login cannot be read", "install claude, then run "+logins.Claude.Exit()+" in it")
	}
	return f.login(logins.Claude, loginFine+"; a login the server has ended shows only when an agent stops on it",
		"Claude Code did not say whether it is logged in, so it was not checked")
}

// login is l's line: fine or unread is its detail when it works, or when its check said nothing.
func (f Found) login(l logins.Login, fine, unread string) Result {
	name, state := string(l)+" login", logins.NotChecked
	for _, c := range f.Logins {
		if c.Login == l {
			state = c.State
		}
	}
	switch state {
	case logins.Fine:
		return ok(name, fine)
	case logins.Bad:
		return missing(name, loginBad, l.Exit())
	}
	return Result{Name: name, Status: NotConfirmed, Detail: unread}
}
