//go:build integration

package main

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/AhmetKoca32/company-scorecard-v2/internal/identity/domain"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/identity/infra"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/testsupport/pg"
)

const hmacKey = "0123456789abcdef0123456789abcdef"

// freePort asks the system for a port nobody uses; API_PORT=0 is not a valid setting.
func freePort(t *testing.T) string {
	t.Helper()
	var lc net.ListenConfig
	l, err := lc.Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = l.Close() }()
	return strconv.Itoa(l.Addr().(*net.TCPAddr).Port)
}

func environment(t *testing.T, runtimeURL, adminURL string) (base string) {
	t.Helper()
	port := freePort(t)
	for k, v := range map[string]string{
		"API_PORT": port, "DATABASE_URL": runtimeURL, "MIGRATE_DATABASE_URL": adminURL, "LOG_HMAC_KEY": hmacKey,
		"ARGON2_MEMORY_KIB": "8", "ARGON2_TIME": "1", "ARGON2_THREADS": "1",
	} {
		t.Setenv(k, v)
	}
	return "http://127.0.0.1:" + port
}

func request(ctx context.Context, method, url, token, body string) (int, map[string]any, error) {
	req, err := http.NewRequestWithContext(ctx, method, url, strings.NewReader(body))
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", "10000000-0000-4000-8000-000000000001")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer func() { _ = res.Body.Close() }()
	var out map[string]any
	_ = json.NewDecoder(res.Body).Decode(&out) // /readyz is not JSON
	return res.StatusCode, out, nil
}

// TestIntegrationAPIProcess runs the service as main does: it migrates, serves, answers a login and
// the scorecard through the production wiring, and stops cleanly on SIGTERM.
func TestIntegrationAPIProcess(t *testing.T) {
	ctx := t.Context()
	inst := pg.Start(t)
	base := environment(t, inst.URL, inst.AdminURL)
	done := make(chan error, 1)
	go func() { done <- run() }()

	deadline := time.Now().Add(30 * time.Second)
	for {
		if code, _, err := request(ctx, http.MethodGet, base+"/readyz", "", ""); err == nil && code == http.StatusOK {
			break
		}
		select {
		case err := <-done:
			t.Fatalf("the service stopped before it was ready: %v", err)
		case <-time.After(50 * time.Millisecond):
		}
		if time.Now().After(deadline) {
			t.Fatal("the service did not become ready")
		}
	}

	seed := infra.NewPostgres(inst.AdminPool(t), infra.IDs{}, infra.NewDigester([]byte(hmacKey)))
	hasher, err := infra.NewArgon2(infra.Argon2Params{MemoryKiB: 8, Time: 1, Threads: 1}, 1)
	if err != nil {
		t.Fatal(err)
	}
	hash, err := hasher.Hash(ctx, "correct horse battery")
	if err != nil {
		t.Fatal(err)
	}
	org, err := seed.CreateOrganization(ctx, "Acme")
	if err != nil {
		t.Fatal(err)
	}
	if err := seed.CreateUser(ctx, domain.User{OrganizationID: org, Email: "a@example.com", Name: "Ayşe Yılmaz", PasswordHash: hash, Role: domain.RoleSales}); err != nil {
		t.Fatal(err)
	}

	if code, _, err := request(ctx, http.MethodGet, base+"/api/v1/scorecard", "", ""); err != nil || code != http.StatusUnauthorized {
		t.Errorf("scorecard without a session: %d, %v", code, err)
	}
	code, session, err := request(ctx, http.MethodPost, base+"/api/v1/auth/login", "", `{"email":"a@example.com","password":"correct horse battery"}`)
	if err != nil || code != http.StatusOK {
		t.Fatalf("login: %d, %v", code, err)
	}
	token, _ := session["access_token"].(string)
	code, card, err := request(ctx, http.MethodGet, base+"/api/v1/scorecard", token, "")
	if err != nil || code != http.StatusOK {
		t.Fatalf("scorecard: %d, %v", code, err)
	}
	user, _ := card["user"].(map[string]any)
	organization, _ := card["organization"].(map[string]any)
	if user["name"] != "Ayşe Yılmaz" || user["role"] != "sales" || organization["name"] != "Acme" {
		t.Errorf("scorecard header = %v %v", user, organization)
	}

	// a quote opened through the production wiring is on the scorecard
	code, customer, err := request(ctx, http.MethodPost, base+"/api/v1/customers", token, `{"title":"Aras"}`)
	if err != nil || code != http.StatusCreated {
		t.Fatalf("customer: %d %v, %v", code, customer, err)
	}
	until := time.Now().AddDate(0, 1, 0).Format(time.DateOnly)
	code, quote, err := request(ctx, http.MethodPost, base+"/api/v1/quotes", token,
		`{"customer_id":"`+customer["id"].(string)+`","title":"Depo","amount_kurus":39500000,"valid_until":"`+until+`"}`)
	if err != nil || code != http.StatusCreated {
		t.Fatalf("quote: %d %v, %v", code, quote, err)
	}
	_, card, err = request(ctx, http.MethodGet, base+"/api/v1/scorecard", token, "")
	heroes, _ := card["heroes"].(map[string]any)
	open, _ := heroes["open_quotes"].(map[string]any)
	if err != nil || open["total_kurus"] != 39500000.0 || open["count"] != 1.0 {
		t.Errorf("open quotes on the scorecard = %v, %v", heroes, err)
	}

	// the life cycle runs through the same wiring: names from identity, one change, then the detail
	path := base + "/api/v1/quotes/" + quote["id"].(string)
	code, detail, err := request(ctx, http.MethodGet, path, token, "")
	if err != nil || code != http.StatusOK || detail["responsible"] != "Ayşe Yılmaz" || detail["status"] != "draft" {
		t.Fatalf("detail: %d %v, %v", code, detail, err)
	}
	if code, body, err := request(ctx, http.MethodPost, path+"/send", token, `{"version":0}`); err != nil || code != http.StatusOK {
		t.Fatalf("send: %d %v, %v", code, body, err)
	}
	if _, detail, err = request(ctx, http.MethodGet, path, token, ""); err != nil || detail["status"] != "sent" {
		t.Errorf("detail after the send: %v, %v", detail, err)
	}

	// Ready means run has its signal handler in place, so the signal reaches it and not the test binary.
	if err := syscall.Kill(syscall.Getpid(), syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("a clean stop returns no error, got %v", err)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("the service did not stop on SIGTERM")
	}
	if _, _, err := request(ctx, http.MethodGet, base+"/readyz", "", ""); err == nil {
		t.Error("the port still answers after the stop")
	}
}

// A database that cannot be reached stops the start with an error.
func TestIntegrationAPIRefusesUnreachableDatabase(t *testing.T) {
	nowhere := "postgres://scorecard:x@127.0.0.1:" + freePort(t) + "/scorecard?sslmode=disable&connect_timeout=2"
	environment(t, nowhere, nowhere)
	done := make(chan error, 1)
	go func() { done <- run() }()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("want an error, got a clean stop")
		}
	case <-time.After(30 * time.Second):
		t.Fatal("run did not give up on an unreachable database")
	}
}
