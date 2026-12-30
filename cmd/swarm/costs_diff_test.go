package main

import (
	"errors"
	"io"
)

// costsDiffBroken is a stdin that gives part of a diff and then fails, and a stdout that takes nothing.
type costsDiffBroken struct{ given io.Reader }

func (b costsDiffBroken) Read(p []byte) (int, error) {
	if n, err := b.given.Read(p); err == nil {
		return n, nil
	}
	return 0, errors.New("input/output error")
}

func (costsDiffBroken) Write([]byte) (int, error) { return 0, errors.New("closed pipe") }
