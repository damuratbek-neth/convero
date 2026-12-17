package meta

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"
)

type GraphAPI interface {
	FetchInsights(ctx context.Context, accountID string) error
	FetchCreative(ctx context.Context, creativeID string) error
}

type GraphClient struct {
	BaseURL string
	Token   string
	HTTP    *http.Client
}

func (g *GraphClient) FetchInsights(ctx context.Context, accountID string) error {
	path := "/v27.0/" + url.PathEscape(accountID) + "/insights?fields=impressions,spend"
	return g.get(ctx, path)
}

func (g *GraphClient) FetchCreative(ctx context.Context, creativeID string) error {
	path := "/v27.0/" + url.PathEscape(creativeID) + "?fields=id,name"
	return g.get(ctx, path)
}

func (g *GraphClient) get(ctx context.Context, path string) error {
	if g.Token == "" {
		return fmt.Errorf("meta token")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, g.BaseURL+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+g.Token)
	client := g.HTTP
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode >= 300 {
		return fmt.Errorf("meta status %d", resp.StatusCode)
	}
	return nil
}
