package meta

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

type PhoneProbe struct {
	IsOnBizApp   bool   `json:"is_on_biz_app"`
	PlatformType string `json:"platform_type"`
}

func (p PhoneProbe) Eligible() bool {
	return p.IsOnBizApp && p.PlatformType == "CLOUD_API"
}

// ProbePhone calls the coexistence probe and does not register the phone.
func ProbePhone(ctx context.Context, client *http.Client, baseURL, phoneID string) (PhoneProbe, error) {
	if client == nil {
		client = http.DefaultClient
	}
	endpoint := strings.TrimRight(baseURL, "/") + "/v27.0/" + url.PathEscape(phoneID) + "?fields=is_on_biz_app,platform_type"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return PhoneProbe{}, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return PhoneProbe{}, err
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return PhoneProbe{}, err
	}
	if resp.StatusCode >= 300 {
		return PhoneProbe{}, fmt.Errorf("meta status %d", resp.StatusCode)
	}
	var probe PhoneProbe
	if err := json.Unmarshal(body, &probe); err != nil {
		return PhoneProbe{}, err
	}
	return probe, nil
}
