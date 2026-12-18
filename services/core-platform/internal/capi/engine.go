package capi

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"sync"
	"time"
)

const (
	Freshness      = 7 * 24 * time.Hour
	MessagesPerSec = 20
	TopicQueue     = "capi.dispatch.queue"
	TopicDLQ       = "capi.dispatch.dlq"
)

var hashFields = map[string]struct{}{
	"ph": {}, "em": {}, "fn": {}, "ln": {}, "ct": {}, "st": {}, "zp": {}, "country": {}, "ge": {}, "db": {},
}

var neverHash = map[string]struct{}{
	"ctwa_clid": {}, "fbp": {}, "fbc": {}, "client_ip_address": {}, "client_user_agent": {},
	"ig_sid": {}, "page_scoped_user_id": {},
}

var phiKeys = map[string]struct{}{
	"diagnosis": {}, "medication": {}, "ssn": {}, "dob": {}, "mrn": {}, "patient": {}, "phi": {},
	"ctwa_clid": {}, "fbp": {}, "fbc": {}, "client_ip_address": {}, "client_user_agent": {},
	"ig_sid": {}, "page_scoped_user_id": {},
}

type Referral struct {
	AdID       string
	AdsetID    string
	CampaignID string
	Thumbnail  string
}

type Event struct {
	WorkspaceID   string
	RegionID      string
	DatasetID     string
	EventID       string
	EventName     string
	Channel       string
	PhoneNumberID string
	EventTime     time.Time
	Fields        map[string]string
	PageID        string
	WABA          string
	ExternalID    string
	StatusAd      bool
	HealthSafe    bool
	Custom        map[string]string
	Referral      *Referral
}

type Result struct {
	Disposition string
	EventName   string
	Topic       string
	Key         string
	Hashed      map[string]string
	Custom      map[string]string
	Snapshot    *Referral
	Attempts    int
	EventTime   time.Time
}

type Sender interface {
	Send(ctx context.Context, event Event) error
}

type SenderFunc func(ctx context.Context, event Event) error

func (f SenderFunc) Send(ctx context.Context, event Event) error { return f(ctx, event) }

type Engine struct {
	Wave2       bool
	Now         func() time.Time
	Sender      Sender
	Sleep       func(time.Duration)
	Jitter      func() float64
	MaxAttempts int
	limiter     *Limiter
	gate        RateGate
	ledger      LedgerStore
	snaps       *Snapshots
}

func NewEngineWithLedger(ledger LedgerStore) *Engine {
	if ledger == nil {
		panic("capi_idempotency_ledger is not configured")
	}
	return &Engine{
		Wave2:       true,
		Now:         time.Now,
		Sleep:       func(time.Duration) {},
		Jitter:      func() float64 { return 0 },
		MaxAttempts: 5,
		Sender:      SenderFunc(func(context.Context, Event) error { return nil }),
		limiter:     NewLimiter(MessagesPerSec),
		ledger:      ledger,
		snaps:       NewSnapshots(),
	}
}

var durable LedgerStore

func ConfigureLedger(store LedgerStore) {
	durable = store
}

func NewDurableEngine() (*Engine, error) {
	if durable == nil {
		return nil, errors.New("capi_idempotency_ledger is not configured")
	}
	return NewEngineWithLedger(durable), nil
}

func (e *Engine) Dispatch(ctx context.Context, event Event) (Result, error) {
	hashed := map[string]string{}
	for name, value := range event.Fields {
		digest, err := HashField(name, value, e.Wave2)
		if err != nil {
			return Result{}, err
		}
		hashed[name] = digest
	}
	if event.StatusAd {
		if err := StatusAdsOK(event.PageID, event.WABA, hashed["ph"], event.ExternalID); err != nil {
			return Result{Disposition: "rejected_status_ads", EventName: event.EventName}, nil
		}
	}
	custom := event.Custom
	if event.HealthSafe {
		custom = StripPHI(custom)
	}
	var snapshot *Referral
	if event.Referral != nil {
		saved := e.snaps.Observe(event.WorkspaceID, event.PhoneNumberID, *event.Referral)
		snapshot = &saved
	}
	name := event.EventName
	now := e.Now()
	if disposition, ok, err := e.ledger.Get(ctx, event); err != nil {
		return Result{}, err
	} else if ok && disposition == "reserved" {
		return Result{Disposition: "reserved", EventName: name, Topic: TopicQueue, Key: event.DatasetID, Hashed: hashed, Custom: custom, Snapshot: snapshot, Attempts: 0, EventTime: event.EventTime}, nil
	} else if ok {
		return Result{Disposition: "duplicate", EventName: name, Topic: TopicQueue, Key: event.DatasetID, Hashed: hashed, Custom: custom, Snapshot: snapshot, Attempts: 0}, nil
	}
	if !event.EventTime.IsZero() && now.Sub(event.EventTime) > Freshness {
		disposition := "rejected_stale"
		if name == "Purchase" {
			disposition = "dropped_stale"
		}
		if err := e.ledger.Commit(ctx, event, disposition); err != nil {
			return Result{}, err
		}
		return Result{
			Disposition: disposition,
			EventName:   name,
			Topic:       TopicQueue,
			Key:         event.DatasetID,
			EventTime:   event.EventTime,
		}, nil
	}
	allowed, err := e.allow(ctx, event.PhoneNumberID, now)
	if err != nil {
		return Result{}, err
	}
	if !allowed {
		return Result{Disposition: "rate_limited", EventName: name, Topic: TopicQueue, Key: event.DatasetID}, nil
	}
	if err := e.ledger.Reserve(ctx, event); err != nil {
		if errors.Is(err, ErrExists) {
			return Result{Disposition: "duplicate", EventName: name, Topic: TopicQueue, Key: event.DatasetID, Hashed: hashed, Custom: custom, Snapshot: snapshot}, nil
		}
		return Result{}, err
	}
	event.EventName = name
	var last error
	attempts := 0
	for attempts < e.MaxAttempts {
		attempts++
		last = e.Sender.Send(ctx, event)
		if last == nil {
			if err := e.ledger.Finish(ctx, event, "accepted"); err != nil {
				return Result{}, err
			}
			return Result{
				Disposition: "accepted",
				EventName:   name,
				Topic:       TopicQueue,
				Key:         event.DatasetID,
				Hashed:      hashed,
				Custom:      custom,
				Snapshot:    snapshot,
				Attempts:    attempts,
			}, nil
		}
		if attempts < e.MaxAttempts {
			e.Sleep(Backoff(attempts-1, e.Jitter()))
		}
	}
	if err := e.ledger.Finish(ctx, event, "dlq"); err != nil {
		return Result{}, err
	}
	return Result{
		Disposition: "dlq",
		EventName:   name,
		Topic:       TopicDLQ,
		Key:         event.DatasetID,
		Hashed:      hashed,
		Custom:      custom,
		Snapshot:    snapshot,
		Attempts:    attempts,
	}, last
}

func (e *Engine) allow(ctx context.Context, phone string, now time.Time) (bool, error) {
	if e.gate != nil {
		return e.gate.Allow(ctx, phone, now)
	}
	if e.limiter == nil {
		e.limiter = NewLimiter(MessagesPerSec)
	}
	return e.limiter.Allow(phone, now), nil
}

func (e *Engine) UseRateGate(gate RateGate) {
	e.gate = gate
}

// HoldAutoDispatch keeps level 0 and level 3 with a person until ten paying accounts.
func HoldAutoDispatch(paying int) bool {
	return paying < 10
}

func StatusAdsOK(pageID, waba, phHash, externalID string) error {
	if pageID != "" && waba != "" && phHash != "" {
		return nil
	}
	if externalID != "" && (pageID == "" || waba == "" || phHash == "") {
		return errors.New("external_id alone")
	}
	return errors.New("status ads")
}

func StripPHI(custom map[string]string) map[string]string {
	out := map[string]string{}
	for key, value := range custom {
		if _, blocked := phiKeys[strings.ToLower(key)]; blocked || strings.HasPrefix(strings.ToLower(key), "phi_") {
			continue
		}
		out[key] = value
	}
	return out
}

func HashField(name, value string, wave2 bool) (string, error) {
	if _, blocked := neverHash[name]; blocked {
		return "", errors.New("field is not hashed")
	}
	if _, ok := hashFields[name]; !ok {
		return "", errors.New("field")
	}
	normalized := strings.ToLower(strings.TrimSpace(value))
	switch name {
	case "ph":
		normalized = NormalizePhone(value)
	case "em":
		normalized = NormalizeEmail(value, wave2)
	}
	sum := sha256.Sum256([]byte(normalized))
	return hex.EncodeToString(sum[:]), nil
}

func NormalizePhone(raw string) string {
	var b strings.Builder
	for _, r := range raw {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func NormalizeEmail(raw string, wave2 bool) string {
	trimmed := strings.ToLower(strings.TrimSpace(raw))
	if !wave2 {
		return trimmed
	}
	local, domain, ok := strings.Cut(trimmed, "@")
	if !ok || (domain != "gmail.com" && domain != "googlemail.com") {
		return trimmed
	}
	if idx := strings.IndexByte(local, '+'); idx >= 0 {
		local = local[:idx]
	}
	return strings.ReplaceAll(local, ".", "") + "@" + domain
}

func Backoff(attempt int, jitter float64) time.Duration {
	if attempt < 0 {
		attempt = 0
	}
	if jitter < 0 {
		jitter = 0
	}
	if jitter > 1 {
		jitter = 1
	}
	base := 200 * time.Millisecond
	delay := base << attempt
	return delay/2 + time.Duration(jitter*float64(delay)/2)
}

func ledgerKey(event Event) string {
	return event.WorkspaceID + "|" + event.Channel + "|" + event.DatasetID + "|" + event.EventID
}

type Limiter struct {
	mu    sync.Mutex
	limit int
	hits  map[string]window
}

type window struct {
	sec   int64
	count int
}

func NewLimiter(limit int) *Limiter {
	return &Limiter{limit: limit, hits: map[string]window{}}
}

func (l *Limiter) Allow(phone string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	sec := now.Unix()
	state := l.hits[phone]
	if state.sec != sec {
		state = window{sec: sec}
	}
	if state.count >= l.limit {
		l.hits[phone] = state
		return false
	}
	state.count++
	l.hits[phone] = state
	return true
}

// ErrExists is a ledger primary key that is already reserved or finished.
var ErrExists = errors.New("ledger row exists")

// RateGate is the cell-wide 20 messages per second counter.
// Production uses Valkey so a second platform replica shares the count.
type RateGate interface {
	Allow(ctx context.Context, phone string, now time.Time) (bool, error)
}

// LedgerStore is capi_idempotency_ledger. The key is
// (workspace_id, channel, dataset_id, event_id).
// MemoryLedger is a test double. Production startup uses PostgresLedger.
// Reserve is written before the Graph call. Finish moves reserved to a terminal disposition.
type LedgerStore interface {
	Get(ctx context.Context, event Event) (disposition string, ok bool, err error)
	Commit(ctx context.Context, event Event, disposition string) error
	Reserve(ctx context.Context, event Event) error
	Finish(ctx context.Context, event Event, disposition string) error
}

type MemoryLedger struct {
	mu   sync.Mutex
	rows map[string]string
}

func NewMemoryLedger() *MemoryLedger { return &MemoryLedger{rows: map[string]string{}} }

func (l *MemoryLedger) Get(_ context.Context, event Event) (string, bool, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	value, ok := l.rows[ledgerKey(event)]
	return value, ok, nil
}

func (l *MemoryLedger) Commit(_ context.Context, event Event, disposition string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	key := ledgerKey(event)
	if _, ok := l.rows[key]; ok {
		return nil
	}
	l.rows[key] = disposition
	return nil
}

func (l *MemoryLedger) Reserve(_ context.Context, event Event) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	key := ledgerKey(event)
	if _, ok := l.rows[key]; ok {
		return ErrExists
	}
	l.rows[key] = "reserved"
	return nil
}

func (l *MemoryLedger) Finish(_ context.Context, event Event, disposition string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	key := ledgerKey(event)
	if l.rows[key] != "reserved" {
		return ErrExists
	}
	l.rows[key] = disposition
	return nil
}

func (l *MemoryLedger) Put(event Event, disposition string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.rows[ledgerKey(event)] = disposition
}

type Snapshots struct {
	mu   sync.Mutex
	rows map[string]Referral
}

func NewSnapshots() *Snapshots { return &Snapshots{rows: map[string]Referral{}} }

func (s *Snapshots) Observe(workspace, phone string, ref Referral) Referral {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := workspace + "|" + phone + "|" + ref.AdID
	if existing, ok := s.rows[key]; ok {
		return existing
	}
	s.rows[key] = ref
	return ref
}
