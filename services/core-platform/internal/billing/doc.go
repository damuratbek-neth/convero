// Package billing is the Paddle fiat boundary. Genesis does not call Paddle.
package billing

type Store struct{}

func Boundary() string { return "billing" }
