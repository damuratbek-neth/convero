package meta

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestGraphProbeAndDispatch(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v27.0/1555" {
			_, _ = w.Write([]byte(`{"is_on_biz_app":true,"platform_type":"CLOUD_API"}`))
			return
		}
		if r.URL.Path == "/v27.0/dataset-1/events" && r.Method == http.MethodPost {
			_, _ = w.Write([]byte(`{"emq":9.1}`))
			return
		}
		_, _ = w.Write([]byte(`{"id":"ad-1"}`))
	}))
	defer server.Close()
	graph := &GraphClient{BaseURL: server.URL, HTTP: server.Client()}
	probe, err := graph.Probe(context.Background(), "1555")
	if err != nil || !probe.IsOnBizApp || probe.PlatformType != "CLOUD_API" {
		t.Fatal(err, probe)
	}
	result, err := graph.Dispatch(context.Background(), "dataset-1", []byte(`{"event_name":"Purchase"}`))
	if err != nil || result.Status != 200 || result.EMQ != 9.1 {
		t.Fatal(err, result)
	}
	if err = graph.SyncState(context.Background(), "1555"); err != nil {
		t.Fatal(err)
	}
	if err = graph.History(context.Background(), "1555"); err != nil {
		t.Fatal(err)
	}
	if err = graph.Ad(context.Background(), "ad-1"); err != nil {
		t.Fatal(err)
	}
}
