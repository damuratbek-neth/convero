package meta

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

type scripted struct {
	calls int
}

func (s *scripted) FetchInsights(context.Context, string) error {
	s.calls++
	if s.calls%40 == 0 {
		return errors.New("meta")
	}
	return nil
}

func (s *scripted) FetchCreative(context.Context, string) error {
	s.calls++
	return nil
}

func TestAccumulatorStaysOff(t *testing.T) {
	t.Setenv("META_ACCUMULATOR_ENABLED", "")
	if AccumulatorEnabled() {
		t.Fatal("accumulator enabled")
	}
	client := &scripted{}
	stats, err := (&Accumulator{Enabled: false, Client: client}).Run(context.Background(), []string{"act_1"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if stats.Calls != 0 || client.calls != 0 {
		t.Fatalf("calls %d", stats.Calls)
	}
}

func TestAccumulatorVolume(t *testing.T) {
	accounts := make([]string, 1500)
	for i := range accounts {
		accounts[i] = fmt.Sprintf("act_%d", i)
	}
	client := &scripted{}
	stats, err := (&Accumulator{Enabled: true, Client: client}).Run(context.Background(), accounts, nil)
	if err != nil {
		t.Fatal(err)
	}
	if stats.Calls < 1500 {
		t.Fatalf("calls %d", stats.Calls)
	}
	if stats.ErrorRate() >= 0.10 {
		t.Fatalf("error rate %f", stats.ErrorRate())
	}
}

func TestGraphClientUsesTheMockServer(t *testing.T) {
	var hits int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		if r.Header.Get("Authorization") != "Bearer fixture" {
			http.Error(w, "auth", http.StatusUnauthorized)
			return
		}
		if r.URL.Path != "/v27.0/act_1/insights" && r.URL.Path != "/v27.0/cr_1" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[]}`))
	}))
	defer server.Close()
	client := &GraphClient{BaseURL: server.URL, Token: "fixture", HTTP: server.Client()}
	if err := client.FetchInsights(context.Background(), "act_1"); err != nil {
		t.Fatal(err)
	}
	if err := client.FetchCreative(context.Background(), "cr_1"); err != nil {
		t.Fatal(err)
	}
	if hits != 2 {
		t.Fatalf("hits %d", hits)
	}
}
