package client

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/pidginhost/phctl/internal/cmdutil"
)

func TestNewNoToken(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("HOME", tmp)
	t.Setenv("PIDGINHOST_API_TOKEN", "")
	t.Setenv("PIDGINHOST_API_URL", "")

	_, err := New()
	if err == nil {
		t.Fatal("expected error when no token configured")
	}
	if !strings.Contains(err.Error(), "no API token") {
		t.Errorf("error = %q, want it to mention 'no API token'", err)
	}
}

func TestNewWithToken(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("HOME", tmp)
	t.Setenv("PIDGINHOST_API_TOKEN", "test-token-123")
	t.Setenv("PIDGINHOST_API_URL", "")

	client, err := New()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if client == nil {
		t.Fatal("expected non-nil client")
	}
}

func TestNewDoesNotDefaultToProductionForSlashOnlyURL(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("PIDGINHOST_API_TOKEN", "test-token")
	t.Setenv("PIDGINHOST_API_URL", "/")
	c, err := New()
	if err == nil && c.GetConfig().Servers[0].URL != "/" {
		t.Fatal("invalid custom URL selected another server")
	}
}

func TestNewWithConfigFile(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("HOME", tmp)
	t.Setenv("PIDGINHOST_API_TOKEN", "")
	t.Setenv("PIDGINHOST_API_URL", "")

	// Create config file with token
	configDir := tmp + "/.config/phctl"
	if err := os.MkdirAll(configDir, 0700); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	if err := os.WriteFile(configDir+"/config.yaml", []byte("auth_token: file-token\n"), 0600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	client, err := New()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if client == nil {
		t.Fatal("expected non-nil client")
	}
}

// --- RawGet / RawFetchAll tests ---

func withHTTPClient(t *testing.T, c *http.Client) {
	t.Helper()
	old := httpClient
	httpClient = c
	t.Cleanup(func() { httpClient = old })
}

func TestRawGetSuccess(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/billing/funds/" {
			http.NotFound(w, r)
			return
		}
		if got := r.Header.Get("Authorization"); got != "Token test-token" {
			t.Errorf("Authorization = %q, want %q", got, "Token test-token")
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(RawFundsBalance{Balance: "42.50", ThresholdType: "auto"})
	}))
	defer server.Close()

	tmp := t.TempDir()
	t.Setenv("HOME", tmp)
	t.Setenv("PIDGINHOST_API_TOKEN", "test-token")
	t.Setenv("PIDGINHOST_API_URL", server.URL)
	withHTTPClient(t, server.Client())

	var bal RawFundsBalance
	if err := RawGet(context.Background(), "/api/billing/funds/", &bal); err != nil {
		t.Fatalf("RawGet error: %v", err)
	}
	if bal.Balance != "42.50" {
		t.Errorf("Balance = %q, want %q", bal.Balance, "42.50")
	}
	if bal.ThresholdType != "auto" {
		t.Errorf("ThresholdType = %q, want %q", bal.ThresholdType, "auto")
	}
}

func TestRawGetNoToken(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("HOME", tmp)
	t.Setenv("PIDGINHOST_API_TOKEN", "")
	t.Setenv("PIDGINHOST_API_URL", "")

	var dst RawFundsBalance
	err := RawGet(context.Background(), "/api/billing/funds/", &dst)
	if err == nil {
		t.Fatal("expected error when no token configured")
	}
	if !strings.Contains(err.Error(), "no API token") {
		t.Errorf("error = %q, want it to mention 'no API token'", err)
	}
}

func TestRawGetHTTPError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()

	tmp := t.TempDir()
	t.Setenv("HOME", tmp)
	t.Setenv("PIDGINHOST_API_TOKEN", "test-token")
	t.Setenv("PIDGINHOST_API_URL", server.URL)
	withHTTPClient(t, server.Client())

	var dst RawFundsBalance
	err := RawGet(context.Background(), "/api/billing/funds/", &dst)
	if err == nil {
		t.Fatal("expected error for HTTP 500")
	}
	if !strings.Contains(err.Error(), "500") {
		t.Errorf("error = %q, want it to mention status code", err)
	}
}

func TestRawPostJSONSuccess(t *testing.T) {
	type floatingIP struct {
		Id      int32  `json:"id"`
		Address string `json:"address"`
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %s, want POST", r.Method)
		}
		if r.URL.Path != "/api/cloud/floating-ipv4/" {
			http.NotFound(w, r)
			return
		}
		if got := r.Header.Get("Authorization"); got != "Token test-token" {
			t.Errorf("Authorization = %q, want %q", got, "Token test-token")
		}
		if got := r.Header.Get("Content-Type"); got != "application/json" {
			t.Errorf("Content-Type = %q, want application/json", got)
		}
		var body map[string]string
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode request body: %v", err)
		}
		if body["label"] != "ha-db" {
			t.Errorf("label = %q, want ha-db", body["label"])
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(floatingIP{Id: 42, Address: "192.0.2.10"})
	}))
	defer server.Close()

	tmp := t.TempDir()
	t.Setenv("HOME", tmp)
	t.Setenv("PIDGINHOST_API_TOKEN", "test-token")
	t.Setenv("PIDGINHOST_API_URL", server.URL)
	withHTTPClient(t, server.Client())

	var got floatingIP
	err := RawPost(context.Background(), "/api/cloud/floating-ipv4/", map[string]string{"label": "ha-db"}, &got, http.StatusCreated)
	if err != nil {
		t.Fatalf("RawPost error: %v", err)
	}
	if got.Id != 42 || got.Address != "192.0.2.10" {
		t.Errorf("response = %+v, want ID 42/address 192.0.2.10", got)
	}
}

func TestRawDeleteSuccess(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete {
			t.Errorf("method = %s, want DELETE", r.Method)
		}
		if r.URL.Path != "/api/cloud/floating-ipv4/42/" {
			http.NotFound(w, r)
			return
		}
		if got := r.Header.Get("Authorization"); got != "Token test-token" {
			t.Errorf("Authorization = %q, want %q", got, "Token test-token")
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	tmp := t.TempDir()
	t.Setenv("HOME", tmp)
	t.Setenv("PIDGINHOST_API_TOKEN", "test-token")
	t.Setenv("PIDGINHOST_API_URL", server.URL)
	withHTTPClient(t, server.Client())

	if err := RawDelete(context.Background(), "/api/cloud/floating-ipv4/42/"); err != nil {
		t.Fatalf("RawDelete error: %v", err)
	}
}

func TestRawFetchAllSinglePage(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(PaginatedResponse[RawDeposit]{
			Count: 2,
			Results: []RawDeposit{
				{Id: 1, Amount: "10.00", Status: "paid"},
				{Id: 2, Amount: "20.00", Status: "paid"},
			},
			Next: nil,
		})
	}))
	defer server.Close()

	tmp := t.TempDir()
	t.Setenv("HOME", tmp)
	t.Setenv("PIDGINHOST_API_TOKEN", "test-token")
	t.Setenv("PIDGINHOST_API_URL", server.URL)
	withHTTPClient(t, server.Client())

	deposits, err := RawFetchAll[RawDeposit](context.Background(), "/api/billing/deposits/")
	if err != nil {
		t.Fatalf("RawFetchAll error: %v", err)
	}
	if len(deposits) != 2 {
		t.Fatalf("got %d deposits, want 2", len(deposits))
	}
	if deposits[0].Amount != "10.00" {
		t.Errorf("deposits[0].Amount = %q, want %q", deposits[0].Amount, "10.00")
	}
}

func TestRawFetchAllMultiplePages(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		page := r.URL.Query().Get("page")
		switch page {
		case "1":
			next := "page2"
			_ = json.NewEncoder(w).Encode(PaginatedResponse[RawDeposit]{
				Count:   3,
				Results: []RawDeposit{{Id: 1, Amount: "10.00"}},
				Next:    &next,
			})
		case "2":
			_ = json.NewEncoder(w).Encode(PaginatedResponse[RawDeposit]{
				Count:   3,
				Results: []RawDeposit{{Id: 2, Amount: "20.00"}, {Id: 3, Amount: "30.00"}},
				Next:    nil,
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	tmp := t.TempDir()
	t.Setenv("HOME", tmp)
	t.Setenv("PIDGINHOST_API_TOKEN", "test-token")
	t.Setenv("PIDGINHOST_API_URL", server.URL)
	withHTTPClient(t, server.Client())

	deposits, err := RawFetchAll[RawDeposit](context.Background(), "/api/billing/deposits/")
	if err != nil {
		t.Fatalf("RawFetchAll error: %v", err)
	}
	if len(deposits) != 3 {
		t.Fatalf("got %d deposits, want 3", len(deposits))
	}
	if deposits[2].Id != 3 {
		t.Errorf("deposits[2].Id = %d, want 3", deposits[2].Id)
	}
}

func TestRawFetchAllNoToken(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("HOME", tmp)
	t.Setenv("PIDGINHOST_API_TOKEN", "")
	t.Setenv("PIDGINHOST_API_URL", "")

	_, err := RawFetchAll[RawDeposit](context.Background(), "/api/billing/deposits/")
	if err == nil {
		t.Fatal("expected error when no token configured")
	}
}

func TestRawFetchAllRunawayCapped(t *testing.T) {
	var calls atomic.Int64
	next := "always"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(PaginatedResponse[RawDeposit]{
			Count:   999999,
			Results: []RawDeposit{{Id: 1}},
			Next:    &next,
		})
	}))
	defer server.Close()

	tmp := t.TempDir()
	t.Setenv("HOME", tmp)
	t.Setenv("PIDGINHOST_API_TOKEN", "test-token")
	t.Setenv("PIDGINHOST_API_URL", server.URL)
	withHTTPClient(t, server.Client())

	_, err := RawFetchAll[RawDeposit](context.Background(), "/api/billing/deposits/")
	if err == nil {
		t.Fatal("expected error when server never returns nil Next, got nil")
	}
	if got := calls.Load(); got > int64(cmdutil.MaxPages) {
		t.Errorf("server called %d times, must cap at MaxPages=%d", got, cmdutil.MaxPages)
	}
}

func TestRawGetHonorsContextCancellation(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
	}))
	defer server.Close()

	tmp := t.TempDir()
	t.Setenv("HOME", tmp)
	t.Setenv("PIDGINHOST_API_TOKEN", "test-token")
	t.Setenv("PIDGINHOST_API_URL", server.URL)
	withHTTPClient(t, server.Client())

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	var dst RawFundsBalance
	err := RawGet(ctx, "/api/billing/funds/", &dst)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("RawGet() error = %v, want context.Canceled", err)
	}
}
