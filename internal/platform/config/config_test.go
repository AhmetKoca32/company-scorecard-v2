package config

import (
	"errors"
	"testing"
	"time"
)

func lookupOf(m map[string]string) func(string) (string, bool) {
	return func(k string) (string, bool) { v, ok := m[k]; return v, ok }
}

func TestLoadDefaults(t *testing.T) {
	cfg, err := Load(lookupOf(map[string]string{"DATABASE_URL": "postgres://x"}))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Addr != ":8080" || cfg.DatabaseURL != "postgres://x" {
		t.Fatalf("unexpected config: %+v", cfg)
	}
}

func TestLoadMissingDatabaseURL(t *testing.T) {
	if _, err := Load(lookupOf(nil)); !errors.Is(err, ErrMissing) {
		t.Fatalf("want ErrMissing, got %v", err)
	}
}

func TestLoadBadPort(t *testing.T) {
	_, err := Load(lookupOf(map[string]string{"DATABASE_URL": "x", "API_PORT": "99999"}))
	if err == nil {
		t.Fatal("want error for invalid port")
	}
}

// The address is built from the parsed port, so a spelling Atoi accepts still gives a valid one.
func TestLoadPortIsNormalized(t *testing.T) {
	for v, want := range map[string]string{"+80": ":80", "08080": ":8080", "9000": ":9000"} {
		cfg, err := Load(lookupOf(map[string]string{"DATABASE_URL": "x", "API_PORT": v}))
		if err != nil || cfg.Addr != want {
			t.Errorf("API_PORT=%q: got %q, %v, want %q", v, cfg.Addr, err, want)
		}
	}
}

func TestLoadQuoteWriteRate(t *testing.T) {
	cfg, err := Load(lookupOf(map[string]string{"DATABASE_URL": "x"}))
	if err != nil || cfg.QuoteWriteRatePerMinute != 30 {
		t.Fatalf("default: %+v, %v", cfg, err)
	}
	cfg, err = Load(lookupOf(map[string]string{"DATABASE_URL": "x", "QUOTE_WRITE_RATE_PER_MINUTE": "5"}))
	if err != nil || cfg.QuoteWriteRatePerMinute != 5 {
		t.Fatalf("override: %+v, %v", cfg, err)
	}
	for _, v := range []string{"0", "-1", "x"} {
		if _, err := Load(lookupOf(map[string]string{"DATABASE_URL": "x", "QUOTE_WRITE_RATE_PER_MINUTE": v})); err == nil {
			t.Errorf("%q must be refused: an allowance of none would stop every entry", v)
		}
	}
}

func TestLoadQuoteDetailRate(t *testing.T) {
	for v, want := range map[string]int{"": 60, "5": 5} {
		cfg, err := Load(lookupOf(map[string]string{"DATABASE_URL": "x", "QUOTE_DETAIL_RATE_PER_MINUTE": v}))
		if err != nil || cfg.QuoteDetailRatePerMinute != want || cfg.QuoteWriteRatePerMinute != 30 {
			t.Errorf("%q: %+v, %v", v, cfg, err)
		}
	}
	for _, v := range []string{"0", "-1", "x"} {
		if _, err := Load(lookupOf(map[string]string{"DATABASE_URL": "x", "QUOTE_DETAIL_RATE_PER_MINUTE": v})); err == nil {
			t.Errorf("%q must be refused", v)
		}
	}
}

const goodKey = "0123456789abcdef0123456789abcdef"

func TestLoadAuthDefaults(t *testing.T) {
	a, err := LoadAuth(lookupOf(map[string]string{"LOG_HMAC_KEY": goodKey}))
	if err != nil {
		t.Fatal(err)
	}
	if a.MaxFailures != 5 || a.LockDuration != 15*time.Minute || a.LoginRatePerMinute != 10 ||
		a.AccessTTL != 15*time.Minute || a.RefreshTTL != 7*24*time.Hour || !a.CookieSecure || len(a.TrustedProxies) != 0 {
		t.Fatalf("unexpected defaults: %+v", a)
	}
}

func TestLoadAuthRequiresKey(t *testing.T) {
	if _, err := LoadAuth(lookupOf(nil)); !errors.Is(err, ErrMissing) {
		t.Fatalf("want ErrMissing, got %v", err)
	}
	if _, err := LoadAuth(lookupOf(map[string]string{"LOG_HMAC_KEY": "short"})); err == nil {
		t.Fatal("want error for a short key")
	}
}

func TestLoadAuthOverridesAndErrors(t *testing.T) {
	a, err := LoadAuth(lookupOf(map[string]string{
		"LOG_HMAC_KEY": goodKey, "LOGIN_MAX_FAILURES": "3", "LOGIN_LOCK_MINUTES": "30",
		"TRUSTED_PROXY_CIDRS": "10.0.0.0/8, 192.168.0.0/16", "AUTH_COOKIE_SECURE": "false",
	}))
	if err != nil || a.MaxFailures != 3 || a.LockDuration != 30*time.Minute || len(a.TrustedProxies) != 2 || a.CookieSecure {
		t.Fatalf("unexpected: %+v %v", a, err)
	}
	for name, env := range map[string]map[string]string{
		"bad int":  {"LOG_HMAC_KEY": goodKey, "LOGIN_MAX_FAILURES": "x"},
		"zero":     {"LOG_HMAC_KEY": goodKey, "LOGIN_MAX_FAILURES": "0"},
		"bad cidr": {"LOG_HMAC_KEY": goodKey, "TRUSTED_PROXY_CIDRS": "nonsense"},
		"bad bool": {"LOG_HMAC_KEY": goodKey, "AUTH_COOKIE_SECURE": "maybe"},
	} {
		if _, err := LoadAuth(lookupOf(env)); err == nil {
			t.Errorf("%s: want error", name)
		}
	}
}

func TestLoadAdminRequiresItsOwnURL(t *testing.T) {
	if _, err := LoadAdmin(lookupOf(map[string]string{"DATABASE_URL": "postgres://runtime"})); !errors.Is(err, ErrMissing) {
		t.Fatalf("the runtime URL must not stand in for the owner's: %v", err)
	}
	got, err := LoadAdmin(lookupOf(map[string]string{"MIGRATE_DATABASE_URL": "postgres://owner"}))
	if err != nil || got != "postgres://owner" {
		t.Fatalf("got %q, %v", got, err)
	}
}
