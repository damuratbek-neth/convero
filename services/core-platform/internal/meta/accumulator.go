package meta

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"strings"
	"time"
)

type Accumulator struct {
	Enabled bool
	Client  GraphAPI
}

type Stats struct {
	Calls  int
	Errors int
}

func (s Stats) ErrorRate() float64 {
	if s.Calls == 0 {
		return 0
	}
	return float64(s.Errors) / float64(s.Calls)
}

func (a *Accumulator) Run(ctx context.Context, accounts, creatives []string) (Stats, error) {
	if !a.Enabled {
		return Stats{}, nil
	}
	if a.Client == nil {
		return Stats{}, errors.New("client")
	}
	var stats Stats
	for _, account := range accounts {
		stats.Calls++
		if err := a.Client.FetchInsights(ctx, account); err != nil {
			stats.Errors++
		}
	}
	for _, creative := range creatives {
		stats.Calls++
		if err := a.Client.FetchCreative(ctx, creative); err != nil {
			stats.Errors++
		}
	}
	return stats, nil
}

// MaybeStart calls Graph only when META_ACCUMULATOR_ENABLED=true.
func MaybeStart(ctx context.Context) {
	if !AccumulatorEnabled() {
		log.Print("meta accumulator disabled")
		return
	}
	token := os.Getenv("META_GRAPH_TOKEN")
	accounts := splitCSV(os.Getenv("META_AD_ACCOUNT_IDS"))
	if token == "" || len(accounts) == 0 {
		log.Print("meta accumulator enabled without accounts")
		return
	}
	base := os.Getenv("META_GRAPH_BASE_URL")
	if base == "" {
		base = "https://graph.facebook.com"
	}
	client := &GraphClient{
		BaseURL: base,
		Token:   token,
		HTTP:    &http.Client{Timeout: 10 * time.Second},
	}
	acc := &Accumulator{Enabled: true, Client: client}
	go func() {
		stats, err := acc.Run(ctx, accounts, nil)
		log.Printf("meta accumulator calls=%d errors=%d err=%v", stats.Calls, stats.Errors, err)
	}()
}

func splitCSV(value string) []string {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	parts := strings.Split(value, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part != "" {
			out = append(out, part)
		}
	}
	return out
}
