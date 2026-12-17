package prodguard

import (
	"strings"
	"testing"
)

func TestProductionBlock(t *testing.T) {
	t.Setenv("APP_ENV", "")
	t.Setenv("NODE_ENV", "")
	if Block() != "" {
		t.Fatal(Block())
	}
	t.Setenv("NODE_ENV", "production")
	got := Block()
	if got == "" || !strings.Contains(got, "DATABASE_URL") || !strings.Contains(got, "disabled in production") {
		t.Fatal(got)
	}
	t.Setenv("NODE_ENV", "development")
	t.Setenv("APP_ENV", "production")
	for _, name := range required {
		t.Setenv(name, "set")
	}
	got = Block()
	if got == "" || strings.Contains(got, "missing") || !strings.Contains(got, "disabled in production") {
		t.Fatal(got)
	}
}
