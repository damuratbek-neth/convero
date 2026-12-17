// Package meta is the Graph v27.0 boundary. Genesis does not call Graph.
package meta

type Store struct{}

func Boundary() string { return "meta" }
