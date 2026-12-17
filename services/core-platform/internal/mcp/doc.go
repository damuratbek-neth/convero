// Package mcp is the Model Context Protocol boundary. Genesis does not serve tools.
package mcp

type Store struct{}

func Boundary() string { return "mcp" }
