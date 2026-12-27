package anylab

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// The test server binds to the loopback interface only; no external network
// is involved, matching the offline testing rule.
func TestDeviceFlowAgainstLoopbackServer(t *testing.T) {
	polls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1/auth/device":
			_, _ = w.Write([]byte(`{
				"device_code": "devcode",
				"user_code": "ABCD-EFGH",
				"verification_uri": "https://account.anylab.vn/device",
				"expires_in": 900,
				"interval": 5
			}`))
		case "/v1/auth/token":
			polls++
			if polls == 1 {
				_, _ = w.Write([]byte(`{"error":"authorization_pending"}`))
				return
			}
			_, _ = w.Write([]byte(`{
				"access_token": "at_1",
				"refresh_token": "rt_1",
				"token_type": "Bearer",
				"expires_in": 900,
				"scope": "profile catalog:read"
			}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	client := &DeviceAuthClient{BaseURL: server.URL, ClientID: "anylab-cli"}
	start, err := client.Start(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if start.UserCode != "ABCD-EFGH" || start.Interval != 5 {
		t.Fatalf("unexpected start: %+v", start)
	}
	// Poll manually first: one pending, then success.
	tokens, tokenErr, err := client.Poll(context.Background(), start.DeviceCode)
	if err != nil {
		t.Fatal(err)
	}
	if tokens != nil || tokenErr != "authorization_pending" {
		t.Fatalf("expected authorization_pending, got %q", tokenErr)
	}
	tokens, tokenErr, err = client.Poll(context.Background(), start.DeviceCode)
	if err != nil {
		t.Fatal(err)
	}
	if tokens == nil || tokens.AccessToken != "at_1" {
		t.Fatalf("expected token, got tokenErr=%q", tokenErr)
	}
	_ = time.Second // keep time import if pacing changes
}
