package resource

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/metacubex/mihomo/common/utils"
	"github.com/metacubex/mihomo/listener/inner"
	"github.com/metacubex/mihomo/log"
)

func TestSafeURLSummaryOmitsCredentialsPathAndQueryValues(t *testing.T) {
	summary := safeURLSummary("https://user:password@example.com/secret/token?api_key=sensitive")

	for _, secret := range []string{"user", "password", "secret", "token", "api_key", "sensitive"} {
		if strings.Contains(summary, secret) {
			t.Fatalf("summary %q leaked %q", summary, secret)
		}
	}
	if summary != "https://example.com path_len=13 query=true" {
		t.Fatalf("unexpected summary: %q", summary)
	}
}

func TestSafeURLSummaryRejectsInvalidURL(t *testing.T) {
	if summary := safeURLSummary("://invalid"); summary != "invalid-url" {
		t.Fatalf("unexpected invalid URL summary: %q", summary)
	}
}

func TestHTTPVehicleFailureLogOmitsURLSecrets(t *testing.T) {
	original := inner.GetTunnel()
	inner.New(nil)
	t.Cleanup(func() { inner.New(original) })

	sub := log.Subscribe()
	defer log.UnSubscribe(sub)
	vehicle := NewHTTPVehicle("https://alice:pw@127.0.0.1:1/sub/privtoken?token=apikey", filepath.Join(t.TempDir(), "sub.yaml"), "provider-proxy", nil, time.Second, 0)
	if _, _, err := vehicle.Read(context.Background(), utils.HashType{}); err == nil {
		t.Fatal("expected fetch through an unavailable proxy to fail")
	}
	const sentinel = "vehicle-log-test-sentinel"
	log.Debugln(sentinel)

	var failure string
	for event := range sub {
		if event.Payload == sentinel {
			break
		}
		if strings.Contains(event.Payload, "fetch failed") {
			failure = event.Payload
		}
	}
	if failure == "" {
		t.Fatal("no fetch failure log")
	}
	for _, secret := range []string{"alice", "privtoken", "apikey"} {
		if strings.Contains(failure, secret) {
			t.Fatalf("failure log leaked %q: %s", secret, failure)
		}
	}
	if !strings.Contains(failure, "tunnel uninitialized") || !strings.Contains(failure, "provider-proxy") {
		t.Fatalf("failure log lost its cause or proxy: %s", failure)
	}
}
