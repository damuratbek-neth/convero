package capi

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestHashAndNeverHash(t *testing.T) {
	phone, err := HashField("ph", "+1 (415) 555-0100", true)
	if err != nil || len(phone) != 64 {
		t.Fatalf("phone %s %v", phone, err)
	}
	email, err := HashField("em", "A.B+tag@gmail.com", true)
	if err != nil {
		t.Fatal(err)
	}
	again, err := HashField("em", "ab@gmail.com", true)
	if err != nil || email != again {
		t.Fatalf("wave2 %s %s", email, again)
	}
	if _, err := HashField("fbp", "fb.1", true); err == nil {
		t.Fatal("hashed fbp")
	}
	if _, err := HashField("ctwa_clid", "x", true); err == nil {
		t.Fatal("hashed ctwa")
	}
}

func TestStatusAdsRejectsExternalIDAlone(t *testing.T) {
	if err := StatusAdsOK("", "", "", "ext-1"); err == nil {
		t.Fatal("external id alone")
	}
	engine := NewEngineWithLedger(NewMemoryLedger())
	result, err := engine.Dispatch(context.Background(), Event{
		WorkspaceID: "ws", DatasetID: "ds", EventID: "e1", EventName: "Lead",
		Channel: "messaging", PhoneNumberID: "1555", StatusAd: true, ExternalID: "ext-1",
		Fields: map[string]string{},
	})
	if err != nil || result.Disposition != "rejected_status_ads" {
		t.Fatalf("%+v %v", result, err)
	}
	ok, err := engine.Dispatch(context.Background(), Event{
		WorkspaceID: "ws", DatasetID: "ds", EventID: "e2", EventName: "Lead",
		Channel: "messaging", PhoneNumberID: "1555", StatusAd: true,
		PageID: "page", WABA: "waba", Fields: map[string]string{"ph": "+14155550100"},
	})
	if err != nil || ok.Disposition != "accepted" || ok.Hashed["ph"] == "" {
		t.Fatalf("%+v %v", ok, err)
	}
}

func TestPHIStripLedgerFreshnessAndRate(t *testing.T) {
	now := time.Date(2026, 12, 17, 0, 0, 0, 0, time.UTC)
	engine := NewEngineWithLedger(NewMemoryLedger())
	engine.Now = func() time.Time { return now }
	var sleeps []time.Duration
	engine.Sleep = func(d time.Duration) { sleeps = append(sleeps, d) }
	engine.Jitter = func() float64 { return 0 }
	failures := 0
	engine.Sender = SenderFunc(func(context.Context, Event) error {
		failures++
		if failures < 3 {
			return errors.New("meta")
		}
		return nil
	})
	stale := now.Add(-8 * 24 * time.Hour)
	purchase, err := engine.Dispatch(context.Background(), Event{
		WorkspaceID: "ws", DatasetID: "ds", EventID: "buy", EventName: "Purchase",
		Channel: "messaging", PhoneNumberID: "1555", EventTime: now,
		HealthSafe: true,
		Custom:     map[string]string{"diagnosis": "secret", "campaign": "spring"},
		Referral:   &Referral{AdID: "ad", AdsetID: "set", CampaignID: "camp", Thumbnail: "first"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if purchase.EventName != "Purchase" || purchase.Disposition != "accepted" || purchase.Topic != TopicQueue {
		t.Fatalf("%+v", purchase)
	}
	if _, ok := purchase.Custom["diagnosis"]; ok || purchase.Custom["campaign"] != "spring" {
		t.Fatalf("custom %#v", purchase.Custom)
	}
	if purchase.Snapshot == nil || purchase.Snapshot.Thumbnail != "first" {
		t.Fatal("snapshot")
	}
	if purchase.Attempts != 3 || len(sleeps) != 2 {
		t.Fatalf("attempts %d sleeps %v", purchase.Attempts, sleeps)
	}
	again, err := engine.Dispatch(context.Background(), Event{
		WorkspaceID: "ws", DatasetID: "ds", EventID: "buy", EventName: "Purchase",
		Channel: "messaging", PhoneNumberID: "1555", EventTime: now,
		Referral: &Referral{AdID: "ad", AdsetID: "other", CampaignID: "other", Thumbnail: "second"},
	})
	if err != nil || again.Disposition != "duplicate" {
		t.Fatalf("dedup %+v %v", again, err)
	}
	if again.Snapshot == nil || again.Snapshot.Thumbnail != "first" {
		t.Fatal("snapshot mutated")
	}
	oldLead, err := engine.Dispatch(context.Background(), Event{
		WorkspaceID: "ws", DatasetID: "ds", EventID: "old", EventName: "Lead",
		Channel: "messaging", PhoneNumberID: "1555", EventTime: stale,
	})
	if err != nil || oldLead.Disposition != "rejected_stale" || !oldLead.EventTime.Equal(stale) {
		t.Fatalf("stale %+v %v", oldLead, err)
	}
	before := failures
	dropped, err := engine.Dispatch(context.Background(), Event{
		WorkspaceID: "ws", DatasetID: "ds", EventID: "old-buy", EventName: "Purchase",
		Channel: "messaging", PhoneNumberID: "1555", EventTime: stale,
	})
	if err != nil || dropped.Disposition != "dropped_stale" || dropped.EventName != "Purchase" || !dropped.EventTime.Equal(stale) || dropped.Attempts != 0 || failures != before {
		t.Fatalf("dropped %+v failures %d err %v", dropped, failures, err)
	}
	engine.limiter = NewLimiter(MessagesPerSec)
	allowed := 0
	for i := 0; i < 21; i++ {
		if engine.limiter.Allow("1555", now) {
			allowed++
		}
	}
	if allowed != MessagesPerSec {
		t.Fatalf("allowed %d", allowed)
	}
}

func TestDLQAfterBackoff(t *testing.T) {
	engine := NewEngineWithLedger(NewMemoryLedger())
	engine.MaxAttempts = 3
	engine.Sender = SenderFunc(func(context.Context, Event) error { return errors.New("down") })
	result, err := engine.Dispatch(context.Background(), Event{
		WorkspaceID: "ws", DatasetID: "ds", EventID: "x", EventName: "Lead",
		Channel: "web", PhoneNumberID: "1555", EventTime: time.Now(),
	})
	if err == nil || result.Disposition != "dlq" || result.Topic != TopicDLQ || result.Key != "ds" {
		t.Fatalf("%+v %v", result, err)
	}
}

func TestBackoffGrows(t *testing.T) {
	if Backoff(2, 0) <= Backoff(0, 0) {
		t.Fatal("backoff")
	}
	if Backoff(1, 0) == Backoff(1, 1) {
		t.Fatal("jitter")
	}
}
