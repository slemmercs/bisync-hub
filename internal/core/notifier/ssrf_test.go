package notifier

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestValidateWebhookURL_BlocksMetadataAndNonCanonicalIPs(t *testing.T) {
	t.Setenv("ALLOW_PRIVATE_WEBHOOK_URLS", "true")

	blocked := []string{
		"http://169.254.169.254/latest/meta-data/",
		"http://[::ffff:169.254.169.254]/latest/meta-data/",
		"http://[fe80::1]/",
		"http://0.0.0.0/",
		"http://[::]/",
		"http://2852039166/latest/meta-data/", // decimal 169.254.169.254
		"http://0251.0376.0251.0376/",         // octal 169.254.169.254
		"http://0xa9fea9fe/",                  // hex 169.254.169.254
		"http://169.254.43518/",               // shortened 169.254.169.254
		"http://224.0.0.1/",                   // multicast
		"file:///etc/passwd",                  // non-http scheme
		"gopher://127.0.0.1:6379/_INFO",       // non-http scheme
	}

	for _, raw := range blocked {
		t.Run(raw, func(t *testing.T) {
			if _, err := validateWebhookURL(raw); err == nil {
				t.Fatalf("expected %q to be unconditionally blocked", raw)
			}
		})
	}
}

func TestValidateWebhookURL_BlocksPrivateAndLoopbackByDefault(t *testing.T) {
	privateURLs := []string{
		"http://127.0.0.1:8080/notify",
		"http://127.1:8080/notify",
		"http://[::1]:8080/notify",
		"http://10.0.0.1/notify",
		"http://172.16.0.1/notify",
		"http://192.168.1.1/notify",
		"http://100.64.0.1/notify",
	}

	t.Setenv("ALLOW_PRIVATE_WEBHOOK_URLS", "")
	for _, raw := range privateURLs {
		t.Run("default_blocks_"+raw, func(t *testing.T) {
			if _, err := validateWebhookURL(raw); err == nil {
				t.Fatalf("expected %q to be blocked when ALLOW_PRIVATE_WEBHOOK_URLS is unset", raw)
			}
		})
	}

	t.Setenv("ALLOW_PRIVATE_WEBHOOK_URLS", "true")
	for _, raw := range privateURLs {
		t.Run("optin_allows_"+raw, func(t *testing.T) {
			if _, err := validateWebhookURL(raw); err != nil {
				t.Fatalf("expected %q to be allowed when ALLOW_PRIVATE_WEBHOOK_URLS=true, got %v", raw, err)
			}
		})
	}
}

func TestSafeDialContext_BlocksDNSRebindingAndPrivateResolution(t *testing.T) {
	cases := []struct {
		name         string
		allowPrivate bool
		resolved     []net.IPAddr
	}{
		{
			name:         "metadata IP blocked even when allowPrivate=true",
			allowPrivate: true,
			resolved:     []net.IPAddr{{IP: net.ParseIP("169.254.169.254")}},
		},
		{
			name:         "mixed public and metadata IP fails closed",
			allowPrivate: true,
			resolved:     []net.IPAddr{{IP: net.ParseIP("93.184.216.34")}, {IP: net.ParseIP("169.254.169.254")}},
		},
		{
			name:         "loopback resolution blocked by default",
			allowPrivate: false,
			resolved:     []net.IPAddr{{IP: net.ParseIP("127.0.0.1")}},
		},
		{
			name:         "RFC1918 resolution blocked by default",
			allowPrivate: false,
			resolved:     []net.IPAddr{{IP: net.ParseIP("10.1.2.3")}},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dial := safeDialContext(tc.allowPrivate, func(_ context.Context, _ string) ([]net.IPAddr, error) {
				return tc.resolved, nil
			})
			conn, err := dial(context.Background(), "tcp", "rebind.example.com:80")
			if err == nil {
				_ = conn.Close()
				t.Fatalf("expected dial to be blocked for %s", tc.name)
			}
		})
	}
}

func TestSendWebhook_BlocksRedirectToMetadata(t *testing.T) {
	t.Setenv("ALLOW_PRIVATE_WEBHOOK_URLS", "true")

	var targetHits atomic.Int32
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		targetHits.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer target.Close()

	redirector := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL+"/secret", http.StatusFound)
	}))
	defer redirector.Close()

	d := NewDispatcher("BisyncHub", redirector.URL, 5, false, 1.0, "")
	if err := d.SendWebhook("sync_failed", map[string]interface{}{"k": "v"}); err == nil {
		t.Fatal("expected redirect response to be rejected")
	}
	if targetHits.Load() != 0 {
		t.Fatalf("expected 0 requests to redirect target, got %d", targetHits.Load())
	}
}

func TestSendWatchdogPing_BlocksRedirectAndMetadata(t *testing.T) {
	t.Run("direct metadata URL fails without leaking secret", func(t *testing.T) {
		t.Setenv("ALLOW_PRIVATE_WEBHOOK_URLS", "true")
		const secret = "watchdog-secret-token"
		d := NewDispatcher("BisyncHub", "", 5, false, 1.0, "")
		d.SetWatchdog("http://169.254.169.254/latest/meta-data/"+secret, 2)

		err := d.SendWatchdogPing(context.Background())
		if err == nil {
			t.Fatal("expected metadata watchdog URL to be blocked")
		}
		if strings.Contains(err.Error(), secret) {
			t.Fatalf("watchdog error leaked secret: %v", err)
		}
	})

	t.Run("does not follow HTTP redirect", func(t *testing.T) {
		t.Setenv("ALLOW_PRIVATE_WEBHOOK_URLS", "true")
		var targetHits atomic.Int32
		target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			targetHits.Add(1)
			w.WriteHeader(http.StatusOK)
		}))
		defer target.Close()

		redirector := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, target.URL, http.StatusFound)
		}))
		defer redirector.Close()

		d := NewDispatcher("BisyncHub", "", 5, false, 1.0, "")
		d.SetWatchdog(redirector.URL, 2)

		if err := d.SendWatchdogPing(context.Background()); err == nil {
			t.Fatal("expected redirect response to be rejected")
		}
		if targetHits.Load() != 0 {
			t.Fatalf("expected 0 requests to redirect target, got %d", targetHits.Load())
		}
	})
}

func TestSendWebhookEventWithConfig_BlocksRedirectAndLoopbackByDefault(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		http.Redirect(w, r, "http://169.254.169.254/latest/meta-data/", http.StatusFound)
	}))
	defer srv.Close()

	d := NewDispatcher("BisyncHub", "", 5, false, 1.0, "")

	t.Setenv("ALLOW_PRIVATE_WEBHOOK_URLS", "")
	if err := d.SendWebhookEventWithConfig(context.Background(), WebhookConfig{URL: srv.URL}, WebhookEvent{Event: "test"}); err == nil {
		t.Fatal("expected loopback webhook to be blocked when ALLOW_PRIVATE_WEBHOOK_URLS is unset")
	}
	if hits.Load() != 0 {
		t.Fatalf("expected 0 requests while ALLOW_PRIVATE_WEBHOOK_URLS is unset, got %d", hits.Load())
	}

	t.Setenv("ALLOW_PRIVATE_WEBHOOK_URLS", "true")
	if err := d.SendWebhookEventWithConfig(context.Background(), WebhookConfig{URL: srv.URL}, WebhookEvent{Event: "test"}); err == nil {
		t.Fatal("expected redirect response to be rejected")
	}
}

func TestSetWebhookConfig_UsesSafeOutboundClientAndSanitizesErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://169.254.169.254/latest/meta-data/", http.StatusFound)
	}))
	defer srv.Close()

	const secret = "webhook-secret-token-xyz"
	t.Setenv("ALLOW_PRIVATE_WEBHOOK_URLS", "true")
	d := NewDispatcher("BisyncHub", "", 5, false, 1.0, "")
	d.SetWebhookConfig(WebhookConfig{URL: srv.URL + "/" + secret, TimeoutSec: 5})

	err := d.SendWebhook("sync_failed", map[string]interface{}{"msg": "boom"})
	if err == nil {
		t.Fatal("expected redirect response to be rejected after SetWebhookConfig")
	}
	if strings.Contains(err.Error(), secret) {
		t.Fatalf("expected error to redact secret token, got: %v", err)
	}
}
