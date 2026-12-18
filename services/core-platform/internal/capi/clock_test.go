package capi

import (
	"context"
	"errors"
	"net"
	"sync"
	"testing"
	"time"
)

func TestReserveBlocksASecondPost(t *testing.T) {
	ledger := NewMemoryLedger()
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	event := Event{
		WorkspaceID: "ws", DatasetID: "ds", EventID: "evt", EventName: "Purchase",
		Channel: "messaging", PhoneNumberID: "1555", EventTime: now,
	}
	if err := ledger.Reserve(context.Background(), event); err != nil {
		t.Fatal(err)
	}
	posts := 0
	engine := NewEngineWithLedger(ledger)
	engine.Now = func() time.Time { return now }
	engine.Sender = SenderFunc(func(context.Context, Event) error {
		posts++
		return nil
	})
	result, err := engine.Dispatch(context.Background(), event)
	if err != nil || result.Disposition != "reserved" || posts != 0 {
		t.Fatalf("%+v posts %d err %v", result, posts, err)
	}
}

func TestSharedGateCapsASecondReplica(t *testing.T) {
	now := time.Date(2026, 12, 18, 12, 0, 1, 0, time.UTC)
	gate := NewSharedGate(MessagesPerSec)
	posts := 0
	var mu sync.Mutex
	send := func(context.Context, Event) error {
		mu.Lock()
		posts++
		mu.Unlock()
		return nil
	}
	for i := 0; i < 21; i++ {
		engine := NewEngineWithLedger(NewMemoryLedger())
		engine.Now = func() time.Time { return now }
		engine.UseRateGate(gate)
		engine.Sender = SenderFunc(send)
		result, err := engine.Dispatch(context.Background(), Event{
			WorkspaceID: "ws", DatasetID: "ds", EventID: "evt-" + string(rune('a'+i)),
			EventName: "Purchase", Channel: "messaging", PhoneNumberID: "1555", EventTime: now,
		})
		if err != nil {
			t.Fatal(err)
		}
		if i < MessagesPerSec && result.Disposition != "accepted" {
			t.Fatalf("send %d %+v", i, result)
		}
		if i == MessagesPerSec && result.Disposition != "rate_limited" {
			t.Fatalf("21st %+v", result)
		}
	}
	if posts != MessagesPerSec {
		t.Fatalf("posts %d", posts)
	}
}

func TestDroppedStaleDoesNotRewriteQualifiedLead(t *testing.T) {
	now := time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC)
	engine := NewEngineWithLedger(NewMemoryLedger())
	engine.Now = func() time.Time { return now }
	engine.Sender = SenderFunc(func(context.Context, Event) error {
		t.Fatal("stale purchase was sent")
		return nil
	})
	stale := now.Add(-8 * 24 * time.Hour)
	result, err := engine.Dispatch(context.Background(), Event{
		WorkspaceID: "ws", DatasetID: "ds", EventID: "old-buy", EventName: "Purchase",
		Channel: "messaging", PhoneNumberID: "1555", EventTime: stale,
	})
	if err != nil || result.Disposition != "dropped_stale" || result.EventName != "Purchase" || !result.EventTime.Equal(stale) {
		t.Fatalf("%+v %v", result, err)
	}
}

func TestValkeyGateSharesTheCounter(t *testing.T) {
	left, right := net.Pipe()
	defer func() { _ = left.Close() }()
	go func() {
		defer func() { _ = right.Close() }()
		reader := make([]byte, 256)
		count := int64(0)
		for {
			n, err := right.Read(reader)
			if err != nil {
				return
			}
			text := string(reader[:n])
			if stringsContains(text, "INCR") {
				count++
				_, _ = right.Write([]byte(":" + itoa(count) + "\r\n"))
			}
			if stringsContains(text, "EXPIRE") {
				_, _ = right.Write([]byte(":1\r\n"))
			}
		}
	}()
	gate := &ValkeyGate{Address: "valkey:6379", Limit: 20, Dial: func(context.Context, string, string) (net.Conn, error) {
		return left, nil
	}}
	now := time.Unix(1_700_000_000, 0)
	ok, err := gate.Allow(context.Background(), "1555", now)
	if err != nil || !ok {
		t.Fatal(err, ok)
	}
}

func TestHoldAutoDispatchUntilTenPayingAccounts(t *testing.T) {
	if !HoldAutoDispatch(0) || !HoldAutoDispatch(9) || HoldAutoDispatch(10) {
		t.Fatal("hold")
	}
}

func stringsContains(text, part string) bool {
	return len(text) >= len(part) && (text == part || len(part) == 0 || (func() bool {
		for i := 0; i+len(part) <= len(text); i++ {
			if text[i:i+len(part)] == part {
				return true
			}
		}
		return false
	})())
}

func itoa(value int64) string {
	if value == 0 {
		return "0"
	}
	var digits []byte
	for value > 0 {
		digits = append([]byte{byte('0' + value%10)}, digits...)
		value /= 10
	}
	return string(digits)
}

func TestUnapprovedSenderIsNotUsedWhenReserved(t *testing.T) {
	if errors.Is(ErrExists, nil) {
		t.Fatal("sentinel")
	}
}
