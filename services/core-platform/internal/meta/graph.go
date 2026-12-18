package meta

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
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
	if err := g.refuseLiveWithoutToken(); err != nil {
		return err
	}
	if g.Token == "" {
		return fmt.Errorf("meta token")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, g.BaseURL+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+g.Token)
	client := g.client()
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

type CAPIResult struct {
	Status int
	EMQ    float64
}

func (g *GraphClient) Probe(ctx context.Context, phoneID string) (PhoneProbe, error) {
	if err := g.refuseLiveWithoutToken(); err != nil {
		return PhoneProbe{}, err
	}
	return ProbePhone(ctx, g.client(), g.BaseURL, phoneID)
}

func (g *GraphClient) SyncState(ctx context.Context, phoneID string) error {
	return g.call(ctx, "/v27.0/"+url.PathEscape(phoneID)+"/smb_app_state_sync")
}

func (g *GraphClient) History(ctx context.Context, phoneID string) error {
	return g.call(ctx, "/v27.0/"+url.PathEscape(phoneID)+"/history")
}

func (g *GraphClient) Ad(ctx context.Context, adID string) error {
	return g.call(ctx, "/v27.0/"+url.PathEscape(adID)+"?fields=id,name")
}

func (g *GraphClient) call(ctx context.Context, path string) error {
	if err := g.refuseLiveWithoutToken(); err != nil {
		return err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, g.BaseURL+path, nil)
	if err != nil {
		return err
	}
	if g.Token != "" {
		request.Header.Set("Authorization", "Bearer "+g.Token)
	}
	response, err := g.client().Do(request)
	if err != nil {
		return err
	}
	defer func() { _ = response.Body.Close() }()
	_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 1<<20))
	if response.StatusCode >= 300 {
		return fmt.Errorf("meta status %d", response.StatusCode)
	}
	return nil
}

func (g *GraphClient) Dispatch(ctx context.Context, datasetID string, payload []byte) (CAPIResult, error) {
	if g == nil || g.BaseURL == "" || !safeID(datasetID) {
		return CAPIResult{}, fmt.Errorf("graph")
	}
	if liveGraphHost(g.BaseURL) && g.Token == "" {
		return CAPIResult{}, fmt.Errorf("graph token")
	}
	endpoint := strings.TrimRight(g.BaseURL, "/") + "/v27.0/" + url.PathEscape(datasetID) + "/events"
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return CAPIResult{}, err
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := g.client().Do(request)
	if err != nil {
		return CAPIResult{}, err
	}
	defer func() { _ = response.Body.Close() }()
	raw, _ := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	var parsed struct {
		EMQ float64 `json:"emq"`
	}
	_ = json.Unmarshal(raw, &parsed)
	if response.StatusCode >= 300 {
		return CAPIResult{Status: response.StatusCode}, fmt.Errorf("graph status %d", response.StatusCode)
	}
	return CAPIResult{Status: response.StatusCode, EMQ: parsed.EMQ}, nil
}

func (g *GraphClient) client() *http.Client {
	if g != nil && g.HTTP != nil {
		return g.HTTP
	}
	return &http.Client{Timeout: 10 * time.Second}
}

func (g *GraphClient) refuseLiveWithoutToken() error {
	if g == nil || !liveGraphHost(g.BaseURL) {
		return nil
	}
	if strings.TrimSpace(g.Token) == "" {
		return fmt.Errorf("graph token")
	}
	return nil
}

func liveGraphHost(base string) bool {
	parsed, err := url.Parse(base)
	if err != nil {
		return false
	}
	host := strings.ToLower(parsed.Hostname())
	return host == "graph.facebook.com" || strings.HasSuffix(host, ".facebook.com")
}

func safeID(value string) bool {
	if value == "" || len(value) > 64 {
		return false
	}
	for _, char := range value {
		if (char < '0' || char > '9') && (char < 'a' || char > 'z') && (char < 'A' || char > 'Z') && char != '-' && char != '_' {
			return false
		}
	}
	return true
}
