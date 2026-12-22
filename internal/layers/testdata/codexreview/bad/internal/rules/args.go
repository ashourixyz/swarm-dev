package rules

const (
	sub  = "exec"
	verb = "review"
)

// Args builds exec review from constants.
func Args() []string {
	return []string{sub, "--json", verb}
}
