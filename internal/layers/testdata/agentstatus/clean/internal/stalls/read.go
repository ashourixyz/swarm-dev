// Package stalls holds herdrList, a type that may decode agent_status.
package stalls

type herdrList struct {
	Name   string `json:"name"`
	Status string `json:"agent_status"`
}
