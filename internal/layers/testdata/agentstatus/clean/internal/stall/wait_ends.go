// Package stall holds waitEndsList, a type that may decode agent_status.
package stall

type waitEndsList struct {
	Name   string `json:"name"`
	Status string `json:"agent_status"`
}
