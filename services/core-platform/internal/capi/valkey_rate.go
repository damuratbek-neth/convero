package capi

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

// SharedGate is an in-process counter two engines can share.
// It is the test double for the Valkey counter. Production uses ValkeyGate.
type SharedGate struct {
	mu    sync.Mutex
	limit int
	hits  map[string]window
}

func NewSharedGate(limit int) *SharedGate {
	return &SharedGate{limit: limit, hits: map[string]window{}}
}

func (g *SharedGate) Allow(_ context.Context, phone string, now time.Time) (bool, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	sec := now.Unix()
	state := g.hits[phone]
	if state.sec != sec {
		state = window{sec: sec}
	}
	if state.count >= g.limit {
		g.hits[phone] = state
		return false, nil
	}
	state.count++
	g.hits[phone] = state
	return true, nil
}

// ValkeyGate counts CAPI sends in Valkey so every platform replica shares the 20/s cap.
type ValkeyGate struct {
	Address string
	Limit   int
	Dial    func(ctx context.Context, network, address string) (net.Conn, error)
}

func NewValkeyGate(raw string) (*ValkeyGate, error) {
	address, err := valkeyAddress(raw)
	if err != nil {
		return nil, err
	}
	return &ValkeyGate{Address: address, Limit: MessagesPerSec}, nil
}

func valkeyAddress(raw string) (string, error) {
	parsed, err := url.Parse(raw)
	if err != nil {
		return "", err
	}
	host := parsed.Hostname()
	port := parsed.Port()
	if host == "" {
		return "", fmt.Errorf("valkey url")
	}
	if port == "" {
		port = "6379"
	}
	return net.JoinHostPort(host, port), nil
}

func (g *ValkeyGate) Allow(ctx context.Context, phone string, now time.Time) (bool, error) {
	if g.Limit <= 0 {
		g.Limit = MessagesPerSec
	}
	dial := g.Dial
	if dial == nil {
		dial = func(ctx context.Context, network, address string) (net.Conn, error) {
			var dialer net.Dialer
			return dialer.DialContext(ctx, network, address)
		}
	}
	conn, err := dial(ctx, "tcp", g.Address)
	if err != nil {
		return false, err
	}
	defer func() { _ = conn.Close() }()
	key := fmt.Sprintf("capi:rate:%s:%d", phone, now.Unix())
	count, err := respIncr(conn, key)
	if err != nil {
		return false, err
	}
	if count == 1 {
		if err = respExpire(conn, key, 2); err != nil {
			return false, err
		}
	}
	return count <= int64(g.Limit), nil
}

func respIncr(conn net.Conn, key string) (int64, error) {
	if err := writeArray(conn, "INCR", key); err != nil {
		return 0, err
	}
	return readInteger(conn)
}

func respExpire(conn net.Conn, key string, seconds int) error {
	if err := writeArray(conn, "EXPIRE", key, strconv.Itoa(seconds)); err != nil {
		return err
	}
	_, err := readInteger(conn)
	return err
}

func writeArray(conn net.Conn, parts ...string) error {
	var b strings.Builder
	fmt.Fprintf(&b, "*%d\r\n", len(parts))
	for _, part := range parts {
		fmt.Fprintf(&b, "$%d\r\n%s\r\n", len(part), part)
	}
	_, err := conn.Write([]byte(b.String()))
	return err
}

func readInteger(conn net.Conn) (int64, error) {
	line, err := bufio.NewReader(conn).ReadString('\n')
	if err != nil {
		return 0, err
	}
	line = strings.TrimSpace(line)
	if !strings.HasPrefix(line, ":") {
		return 0, fmt.Errorf("valkey %s", line)
	}
	return strconv.ParseInt(strings.TrimPrefix(line, ":"), 10, 64)
}
