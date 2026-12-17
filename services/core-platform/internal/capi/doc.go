// Package capi is the Conversions API boundary. Genesis does not dispatch.
package capi

type Store struct{}

func Boundary() string { return "capi" }
