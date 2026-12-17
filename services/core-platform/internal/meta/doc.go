// Package meta is the Graph v27.0 boundary. Live Graph calls run only when META_ACCUMULATOR_ENABLED=true.
package meta

type Store struct{}

func Boundary() string { return "meta" }
