package attribution

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type Client struct {
	BaseURL  string
	User     string
	Password string
	HTTP     *http.Client
}

func NewClient(baseURL, user, password string) Client {
	return Client{
		BaseURL:  strings.TrimRight(baseURL, "/"),
		User:     user,
		Password: password,
		HTTP:     &http.Client{Timeout: 5 * time.Second},
	}
}

type rowMap map[string]any

func (c Client) Query(ctx context.Context, query string, workspaceID, regionID string) ([]rowMap, error) {
	if !validWorkspace(workspaceID) || !validRegion(regionID) {
		return nil, fmt.Errorf("scope")
	}
	if c.BaseURL == "" {
		return nil, fmt.Errorf("clickhouse")
	}
	endpoint, err := url.Parse(c.BaseURL)
	if err != nil {
		return nil, err
	}
	values := endpoint.Query()
	values.Set("database", "convero")
	values.Set("param_ws", workspaceID)
	values.Set("param_region", regionID)
	if c.User != "" {
		values.Set("user", c.User)
		values.Set("password", c.Password)
	}
	endpoint.RawQuery = values.Encode()
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint.String(), strings.NewReader(query))
	if err != nil {
		return nil, err
	}
	client := c.HTTP
	if client == nil {
		client = http.DefaultClient
	}
	response, err := client.Do(request)
	if err != nil {
		return nil, err
	}
	defer func() { _ = response.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	if response.StatusCode >= 300 {
		return nil, fmt.Errorf("clickhouse status %d", response.StatusCode)
	}
	var rows []rowMap
	for _, line := range strings.Split(strings.TrimSpace(string(body)), "\n") {
		if line == "" {
			continue
		}
		var row rowMap
		if err = json.Unmarshal([]byte(line), &row); err != nil {
			return nil, err
		}
		rows = append(rows, row)
	}
	return rows, nil
}

func (c Client) Exec(ctx context.Context, query string) error {
	if c.BaseURL == "" {
		return fmt.Errorf("clickhouse")
	}
	endpoint, err := url.Parse(c.BaseURL)
	if err != nil {
		return err
	}
	values := endpoint.Query()
	values.Set("database", "convero")
	if c.User != "" {
		values.Set("user", c.User)
		values.Set("password", c.Password)
	}
	endpoint.RawQuery = values.Encode()
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint.String(), strings.NewReader(query))
	if err != nil {
		return err
	}
	client := c.HTTP
	if client == nil {
		client = http.DefaultClient
	}
	response, err := client.Do(request)
	if err != nil {
		return err
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(response.Body, 4096))
		return fmt.Errorf("clickhouse status %d %s", response.StatusCode, body)
	}
	return nil
}

func (c Client) XRay(ctx context.Context, workspaceID, regionID string) (XRay, error) {
	rows, err := c.Query(ctx, `
		SELECT
		  toInt64(sum(spend_minor)) AS spend,
		  (
		    SELECT count()
		    FROM convero.messaging_events
		    WHERE workspace_id = {ws:UUID} AND region_id = {region:String} AND direction = 'inbound'
		  ) AS chats,
		  (
		    SELECT toInt64(sum(ignored_count))
		    FROM convero.sales_leakage_metrics
		    WHERE workspace_id = {ws:UUID} AND region_id = {region:String}
		  ) AS gap
		FROM convero.ad_spend_hourly
		WHERE workspace_id = {ws:UUID} AND region_id = {region:String}
		FORMAT JSONEachRow`, workspaceID, regionID)
	if err != nil {
		return XRay{}, err
	}
	out := XRay{WorkspaceID: workspaceID}
	if len(rows) > 0 {
		out.SpendCents = number(rows[0]["spend"])
		out.Chats = number(rows[0]["chats"])
		out.UnattributedCAPIGap = number(rows[0]["gap"])
	}
	return out, nil
}

func (c Client) Creative(ctx context.Context, workspaceID, regionID string) (string, int, int, error) {
	rows, err := c.Query(ctx, `
		SELECT campaign_id AS name, toInt64(sum(spend_minor)) AS spend
		FROM convero.ad_spend_hourly
		WHERE workspace_id = {ws:UUID} AND region_id = {region:String}
		GROUP BY campaign_id
		ORDER BY spend DESC
		LIMIT 1
		FORMAT JSONEachRow`, workspaceID, regionID)
	if err != nil {
		return "", 0, 0, err
	}
	revenueRows, err := c.Query(ctx, `
		SELECT toInt64(sum(amount_minor)) AS revenue
		FROM convero.attributed_revenue
		WHERE workspace_id = {ws:UUID} AND region_id = {region:String}
		FORMAT JSONEachRow`, workspaceID, regionID)
	if err != nil {
		return "", 0, 0, err
	}
	name := ""
	spend := 0
	if len(rows) > 0 {
		name, _ = rows[0]["name"].(string)
		spend = number(rows[0]["spend"])
	}
	revenue := 0
	if len(revenueRows) > 0 {
		revenue = number(revenueRows[0]["revenue"])
	}
	return name, spend, revenue, nil
}

func (c Client) Health(ctx context.Context, workspaceID, regionID string) (int, error) {
	rows, err := c.Query(ctx, `
		SELECT count() AS accepted
		FROM convero.live_dollar_traces
		WHERE workspace_id = {ws:UUID} AND region_id = {region:String} AND source = 'CAPI HTTP 200'
		FORMAT JSONEachRow`, workspaceID, regionID)
	if err != nil || len(rows) == 0 {
		return 0, err
	}
	return number(rows[0]["accepted"]), nil
}

func (c Client) Trace(ctx context.Context, workspaceID, regionID string) ([]string, string, error) {
	rows, err := c.Query(ctx, `
		SELECT source, toString(trace_id) AS trace_id
		FROM convero.live_dollar_traces
		WHERE workspace_id = {ws:UUID} AND region_id = {region:String}
		ORDER BY occurred_at
		LIMIT 20
		FORMAT JSONEachRow`, workspaceID, regionID)
	if err != nil {
		return nil, "", err
	}
	var steps []string
	traceID := ""
	for _, row := range rows {
		if source, ok := row["source"].(string); ok && source != "" {
			steps = append(steps, source)
		}
		if traceID == "" {
			traceID, _ = row["trace_id"].(string)
		}
	}
	return steps, traceID, nil
}

func number(value any) int {
	switch typed := value.(type) {
	case float64:
		return int(typed)
	case json.Number:
		parsed, _ := typed.Int64()
		return int(parsed)
	default:
		return 0
	}
}

func validWorkspace(id string) bool {
	if len(id) != 36 {
		return false
	}
	for _, char := range id {
		if (char < '0' || char > '9') && (char < 'a' || char > 'f') && char != '-' {
			return false
		}
	}
	return true
}

func validRegion(id string) bool {
	return id == "us-east" || id == "eu-central" || id == "me-central"
}
