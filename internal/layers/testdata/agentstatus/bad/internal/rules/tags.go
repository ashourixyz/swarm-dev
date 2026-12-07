package rules

// list decodes agent_status by its tag, by a tag in another case and by a field's own name. The
// field its tag skips decodes nothing.
type list struct {
	Name         string `json:"name"`
	Status       string `json:"agent_status"`
	Upper        string `json:"AGENT_STATUS,omitempty"`
	Agent_status string
	Agent_Status string `json:"-"`
}

// decode decodes it into a struct inside a function.
func decode() any {
	var v struct {
		S string `json:"agent_status"`
	}
	return v
}
