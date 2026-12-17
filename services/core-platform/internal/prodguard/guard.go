package prodguard

import (
	"os"
	"strings"
)

// Required names are the production process contract. Block refuses to boot while readers are fixtures.
var required = []string{
	"DATABASE_URL",
	"CLICKHOUSE_URL",
	"TEMPORAL_ADDRESS",
	"PADDLE_WEBHOOK_SECRET",
	"META_APP_SECRET",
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
	text := "fixture X-Ray, fixture MCP, and sandbox billing are disabled in production"
	if len(missing) > 0 {
		text += "; missing " + strings.Join(missing, ", ")
	}
	return text
}
