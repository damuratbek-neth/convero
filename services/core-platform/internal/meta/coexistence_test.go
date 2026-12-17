package meta

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestProbeSkipsPhoneRegistration(t *testing.T) {
	var path string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.RequestURI()
		if strings.Contains(r.URL.Path, "register") {
			t.Errorf("phone registration was called: %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"is_on_biz_app":true,"platform_type":"CLOUD_API"}`))
	}))
	defer server.Close()
	probe, err := ProbePhone(context.Background(), server.Client(), server.URL, "15550001111")
	if err != nil {
		t.Fatal(err)
	}
	if !probe.Eligible() {
		t.Fatalf("probe %+v", probe)
	}
	if !strings.Contains(path, "/v27.0/15550001111?fields=is_on_biz_app,platform_type") {
		t.Fatalf("path %s", path)
	}
}

func TestIneligibleProbe(t *testing.T) {
	if (PhoneProbe{IsOnBizApp: false, PlatformType: "CLOUD_API"}).Eligible() {
		t.Fatal("expected ineligible")
	}
	if (PhoneProbe{IsOnBizApp: true, PlatformType: "ON_PREMISE"}).Eligible() {
		t.Fatal("expected ineligible platform")
	}
}

func TestTokenEnvelopeAndRLS(t *testing.T) {
	kek := bytes32()
	rec, err := SealToken(kek, []byte("tenant-token"), "us-east", "phone-1")
	if err != nil {
		t.Fatal(err)
	}
	if rec.Algorithm != "AES-256-GCM" || !strings.HasPrefix(rec.ObjectKey, "us-east/") {
		t.Fatalf("record %+v", rec)
	}
	if strings.Contains(string(rec.Ciphertext), "tenant-token") || strings.Contains(string(rec.DEKWrapped), "tenant-token") {
		t.Fatal("plaintext leaked")
	}
	opened, err := OpenToken(kek, rec)
	if err != nil || string(opened) != "tenant-token" {
		t.Fatalf("open %q %v", opened, err)
	}
	vault := NewCellVault()
	vault.Put("ws-a", rec)
	if _, err := vault.Read("ws-b", rec.ObjectKey); err == nil {
		t.Fatal("cross-workspace read")
	}
	got, err := vault.Read("ws-a", rec.ObjectKey)
	if err != nil || got.SHA256Hex != rec.SHA256Hex {
		t.Fatal(err)
	}
}

func bytes32() []byte {
	out := make([]byte, 32)
	for i := range out {
		out[i] = byte(i + 1)
	}
	return out
}
