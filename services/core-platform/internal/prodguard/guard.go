package prodguard

import (
	"os"
	"strings"
)

// Required names are the production process contract.
// A complete set boots the live adapters. A fixture flag still refuses to boot.
var required = []string{
	"DATABASE_URL",
	"CLICKHOUSE_URL",
	"TEMPORAL_ADDRESS",
	"PADDLE_WEBHOOK_SECRET",
	"META_APP_SECRET",
	"META_GRAPH_BASE_URL",
	"KAFKA_HTTP_URL",
}

func Production() bool {
	return os.Getenv("APP_ENV") == "production" || os.Getenv("NODE_ENV") == "production"
}

func Block() string {
	if !Production() {
		return ""
	}
	var missing []string
	for _, name := range required {
		if strings.TrimSpace(os.Getenv(name)) == "" {
			missing = append(missing, name)
		}
	}
	fixtures := os.Getenv("CONVERO_FIXTURES") == "1" || os.Getenv("UI_FIXTURE") == "1" || os.Getenv("AUTH_PROVIDER") == "mock"
	if len(missing) == 0 && !fixtures {
		return ""
	}
	text := "fixture X-Ray, fixture MCP, and sandbox billing are disabled in production"
	if len(missing) > 0 {
		text += "; missing " + strings.Join(missing, ", ")
	}
	return text
}
