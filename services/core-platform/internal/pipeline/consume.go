package pipeline

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

type Record struct {
	Topic   string
	Payload []byte
}

type Handler func(context.Context, Record) error

func Consume(ctx context.Context, baseURL, group string, topics []string, handle Handler) error {
	base := strings.TrimRight(baseURL, "/")
	instance := group + "-1"
	if err := postJSON(ctx, base+"/consumers/"+group, map[string]string{
		"name": instance, "format": "json", "auto.offset.reset": "earliest",
	}); err != nil {
		return err
	}
	if err := postJSON(ctx, base+"/consumers/"+group+"/instances/"+instance+"/subscription", map[string]any{
		"topics": topics,
	}); err != nil {
		return err
	}
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		records, err := poll(ctx, base+"/consumers/"+group+"/instances/"+instance+"/records")
		if err != nil {
			time.Sleep(time.Second)
			continue
		}
		for _, record := range records {
			if err = handle(ctx, record); err != nil {
				return err
			}
		}
		if len(records) == 0 {
			time.Sleep(300 * time.Millisecond)
		}
	}
}

func Produce(ctx context.Context, baseURL, topic, key string, value any) error {
	return postJSON(ctx, strings.TrimRight(baseURL, "/")+"/topics/"+topic, map[string]any{
		"records": []map[string]any{{"key": key, "value": value}},
	})
}

func postJSON(ctx context.Context, endpoint string, body any) error {
	raw, err := json.Marshal(body)
	if err != nil {
		return err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(raw))
	if err != nil {
		return err
	}
	request.Header.Set("Content-Type", "application/vnd.kafka.v2+json")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return err
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode >= 300 && response.StatusCode != http.StatusConflict {
		snippet, _ := io.ReadAll(io.LimitReader(response.Body, 512))
		return fmt.Errorf("broker status %d %s", response.StatusCode, snippet)
	}
	return nil
}

func poll(ctx context.Context, endpoint string) ([]Record, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("Accept", "application/vnd.kafka.json.v2+json")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return nil, err
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode >= 300 {
		return nil, fmt.Errorf("broker status %d", response.StatusCode)
	}
	var rows []struct {
		Topic string          `json:"topic"`
		Value json.RawMessage `json:"value"`
	}
	if err = json.NewDecoder(response.Body).Decode(&rows); err != nil {
		return nil, err
	}
	out := make([]Record, 0, len(rows))
	for _, row := range rows {
		out = append(out, Record{Topic: row.Topic, Payload: row.Value})
	}
	return out, nil
}
