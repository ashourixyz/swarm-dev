// Package main: codex_review.go is the one file that hands codexreview the adapter.
package main

import (
	"example.com/m/internal/adapter/herdr"
	"example.com/m/internal/codexreview"
	"example.com/m/internal/iface"
)

var codex iface.Codex = herdr.Runner{}

func codexReview() error {
	codexreview.Runner{}.Run(&codex)
	_ = codexreview.Deps{Codex: herdr.Runner{}}
	return codexreview.Review(herdr.Runner{})
}
