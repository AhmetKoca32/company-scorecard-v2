package config

import (
	"errors"
	"testing"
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
