package meta

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"convero.example/core-platform/internal/capi"
)

func TestLiveGraphRefusesWithoutAToken(t *testing.T) {
	called := false
	client := &GraphClient{
		BaseURL: "https://graph.facebook.com",
		HTTP: &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
			called = true
			t.Fatal("live graph was called without a token")
			return nil, nil
		})},
	}
	_, err := client.Dispatch(context.Background(), "dataset-1", []byte(`{}`))
	if err == nil || !strings.Contains(err.Error(), "token") || called {
		t.Fatalf("err %v called %v", err, called)
	}
	if _, err = client.Probe(context.Background(), "15550001111"); err == nil || called {
		t.Fatalf("probe %v called %v", err, called)
	}
	if err = client.History(context.Background(), "15550001111"); err == nil || called {
		t.Fatalf("history %v called %v", err, called)
	}
	if err = client.SyncState(context.Background(), "15550001111"); err == nil || called {
		t.Fatalf("sync %v called %v", err, called)
	}
}

func TestEventsBodyKeepsClickFieldsRaw(t *testing.T) {
	event := capi.Event{
		DatasetID: "dataset-1",
		EventID:   "evt-1",
		EventName: "Purchase",
		Channel:   "messaging",
		EventTime: time.Unix(1_700_000_000, 0).UTC(),
		PageID:    "page-1",
		WABA:      "waba-1",
		Fields: map[string]string{
			"ph":        "+14155550100",
			"ctwa_clid": "click-raw",
		},
		Custom:   map[string]string{"ctwa_clid": "click-raw"},
		StatusAd: true,
	}
	if err := capi.StatusAdsOK(event.PageID, event.WABA, "hashed-phone", ""); err != nil {
		t.Fatal(err)
	}
	body, err := BuildEventsBody(event, 12900)
	if err != nil {
		t.Fatal(err)
	}
	text := string(body)
	if !strings.Contains(text, `"page_id":"page-1"`) || !strings.Contains(text, `"whatsapp_business_account_id":"waba-1"`) {
		t.Fatal(text)
	}
	if !strings.Contains(text, "click-raw") {
		t.Fatal("raw ctwa_clid missing")
	}
	if ContainsDigest(body, []byte("click-raw")) || ContainsDigest(body, []byte("ctwa_clid")) {
		t.Fatal("ctwa_clid was hashed")
	}
	phone, err := capi.HashField("ph", "+14155550100", true)
	if err != nil || !strings.Contains(text, phone) {
		t.Fatal(err, text)
	}
}

func TestStatusAdsExternalIDAloneStaysRejected(t *testing.T) {
	if err := capi.StatusAdsOK("", "", "", "only-external"); err == nil {
		t.Fatal("external_id alone was accepted")
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
