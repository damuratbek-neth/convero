// Package tenants is the workspace boundary. Genesis keeps the type and does not persist.
package tenants

type Store struct{}

func Boundary() string { return "tenants" }
