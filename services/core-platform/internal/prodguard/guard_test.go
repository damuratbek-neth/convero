package prodguard

import (
	"strings"
	"testing"
)

func TestProductionBlock(t *testing.T) {
	t.Setenv("APP_ENV", "")
	t.Setenv("NODE_ENV", "")
	t.Setenv("CONVERO_FIXTURES", "")
	t.Setenv("UI_FIXTURE", "")
	t.Setenv("AUTH_PROVIDER", "")
	if Block() != "" {
		t.Fatal(Block())
	}
	t.Setenv("NODE_ENV", "production")
	got := Block()
	if got == "" || !strings.Contains(got, "DATABASE_URL") || !strings.Contains(got, "META_GRAPH_BASE_URL") || !strings.Contains(got, "disabled in production") {
		t.Fatal(got)
	}
	t.Setenv("NODE_ENV", "development")
	t.Setenv("APP_ENV", "production")
	for _, name := range required {
		t.Setenv(name, "set")
	}
	if Block() != "" {
		t.Fatal(Block())
	}
	t.Setenv("CONVERO_FIXTURES", "1")
	got = Block()
	if got == "" || strings.Contains(got, "missing") || !strings.Contains(got, "disabled in production") {
		t.Fatal(got)
	}
}
