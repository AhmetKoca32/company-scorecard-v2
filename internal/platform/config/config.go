// Package config reads the service configuration from the environment.
package config

import (
	"errors"
	"fmt"
	"net/netip"
	"strconv"
	"strings"
	"time"
)

// Config is the runtime configuration of the API service.
type Config struct {
	// Addr is the listen address, for example ":8080".
	Addr string
	// DatabaseURL is the PostgreSQL connection string.
	DatabaseURL string
	// QuoteWriteRatePerMinute is the per-user allowance on each endpoint that adds a customer or a quote,
	// and on the changes of quotes together.
	QuoteWriteRatePerMinute int
	// QuoteDetailRatePerMinute is the per-user allowance on reading one quote by its id.
	QuoteDetailRatePerMinute int
}

// ErrMissing is returned when a required variable is unset.
var ErrMissing = errors.New("config: required variable missing")

// Load builds a Config from a lookup function (os.LookupEnv in production).
func Load(lookup func(string) (string, bool)) (Config, error) {
	cfg := Config{Addr: ":8080", QuoteWriteRatePerMinute: 30, QuoteDetailRatePerMinute: 60}
	if v, ok := lookup("API_PORT"); ok && v != "" {
		port, err := strconv.Atoi(v)
		if err != nil || port < 1 || port > 65535 {
			return Config{}, fmt.Errorf("config: API_PORT %q is not a valid port", v)
		}
		cfg.Addr = ":" + strconv.Itoa(port) // not v: "+80" and "08080" parse, but are no address
	}
	for name, dst := range map[string]*int{
		"QUOTE_WRITE_RATE_PER_MINUTE": &cfg.QuoteWriteRatePerMinute, "QUOTE_DETAIL_RATE_PER_MINUTE": &cfg.QuoteDetailRatePerMinute,
	} {
		v, ok := lookup(name)
		if !ok || v == "" {
			continue
		}
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 1<<30 {
			return Config{}, fmt.Errorf("config: %s %q is not a valid value", name, v)
		}
		*dst = n
	}
	url, ok := lookup("DATABASE_URL")
	if !ok || url == "" {
		return Config{}, fmt.Errorf("%w: DATABASE_URL", ErrMissing)
	}
	cfg.DatabaseURL = url
	return cfg, nil
}

// LoadAdmin reads the owner's connection string (MIGRATE_DATABASE_URL): the role that owns the schema,
// runs the migrations and serves the setup tool. It is not the runtime role (docs/decisions/0004).
func LoadAdmin(lookup func(string) (string, bool)) (string, error) {
	url, ok := lookup("MIGRATE_DATABASE_URL")
	if !ok || url == "" {
		return "", fmt.Errorf("%w: MIGRATE_DATABASE_URL", ErrMissing)
	}
	return url, nil
}

// Auth holds the authentication settings (spec 0002). Every threshold is configurable.
type Auth struct {
	// LogHMACKey keys the digests of e-mail addresses in the event log and the throttle table.
	LogHMACKey []byte
	// Argon2 cost parameters.
	Argon2MemoryKiB uint32
	Argon2Time      uint32
	Argon2Threads   uint8
	// MaxConcurrentHashes bounds simultaneous password hashing (memory use).
	MaxConcurrentHashes int
	// MaxFailures consecutive failures lock an e-mail for LockDuration.
	MaxFailures  int
	LockDuration time.Duration
	// LoginRatePerMinute is the per-IP login request allowance.
	LoginRatePerMinute int
	AccessTTL          time.Duration
	RefreshTTL         time.Duration
	// TrustedProxies are the peers whose X-Forwarded-For is believed.
	TrustedProxies []netip.Prefix
	// CookieSecure sets the Secure attribute on the refresh cookie (false only for local HTTP).
	CookieSecure bool
}

// minHMACKeyBytes is the shortest accepted LOG_HMAC_KEY.
const minHMACKeyBytes = 32

// LoadAuth builds the authentication settings from the environment. LOG_HMAC_KEY is required.
func LoadAuth(lookup func(string) (string, bool)) (Auth, error) {
	a := Auth{
		MaxConcurrentHashes: 8, MaxFailures: 5, LockDuration: 15 * time.Minute,
		LoginRatePerMinute: 10, AccessTTL: 15 * time.Minute, RefreshTTL: 7 * 24 * time.Hour,
		CookieSecure: true,
	}
	key, ok := lookup("LOG_HMAC_KEY")
	if !ok || key == "" {
		return Auth{}, fmt.Errorf("%w: LOG_HMAC_KEY", ErrMissing)
	}
	if len(key) < minHMACKeyBytes {
		return Auth{}, fmt.Errorf("config: LOG_HMAC_KEY must be at least %d bytes", minHMACKeyBytes)
	}
	a.LogHMACKey = []byte(key)

	var err error
	if a.Argon2MemoryKiB, a.Argon2Time, a.Argon2Threads, err = LoadArgon2(lookup); err != nil {
		return Auth{}, err
	}
	ints := []struct {
		name string
		dst  func(int)
		min  int
	}{
		{"MAX_CONCURRENT_HASHES", func(v int) { a.MaxConcurrentHashes = v }, 1},
		{"LOGIN_MAX_FAILURES", func(v int) { a.MaxFailures = v }, 1},
		{"LOGIN_LOCK_MINUTES", func(v int) { a.LockDuration = time.Duration(v) * time.Minute }, 1},
		{"LOGIN_RATE_PER_MINUTE", func(v int) { a.LoginRatePerMinute = v }, 1},
		{"ACCESS_TTL_MINUTES", func(v int) { a.AccessTTL = time.Duration(v) * time.Minute }, 1},
		{"REFRESH_TTL_HOURS", func(v int) { a.RefreshTTL = time.Duration(v) * time.Hour }, 1},
	}
	for _, f := range ints {
		v, ok := lookup(f.name)
		if !ok || v == "" {
			continue
		}
		n, perr := strconv.Atoi(v)
		if perr != nil || n < f.min || n > 1<<30 {
			err = errors.Join(err, fmt.Errorf("config: %s %q is not a valid value", f.name, v))
			continue
		}
		f.dst(n)
	}
	if v, ok := lookup("AUTH_COOKIE_SECURE"); ok && v != "" {
		b, perr := strconv.ParseBool(v)
		if perr != nil {
			err = errors.Join(err, fmt.Errorf("config: AUTH_COOKIE_SECURE %q is not a boolean", v))
		}
		a.CookieSecure = b
	}
	if v, ok := lookup("TRUSTED_PROXY_CIDRS"); ok && v != "" {
		for _, c := range strings.Split(v, ",") {
			p, perr := netip.ParsePrefix(strings.TrimSpace(c))
			if perr != nil {
				err = errors.Join(err, fmt.Errorf("config: TRUSTED_PROXY_CIDRS entry %q is not a CIDR", c))
				continue
			}
			a.TrustedProxies = append(a.TrustedProxies, p)
		}
	}
	if err != nil {
		return Auth{}, err
	}
	return a, nil
}

// LoadArgon2 reads the Argon2id cost parameters (ARGON2_MEMORY_KIB, ARGON2_TIME, ARGON2_THREADS).
// The defaults are the production setting; the setup command needs only these.
func LoadArgon2(lookup func(string) (string, bool)) (memoryKiB, timeCost uint32, threads uint8, err error) {
	memoryKiB, timeCost, threads = 64*1024, 3, 2
	for _, f := range []struct {
		name string
		dst  func(int)
		min  int
	}{
		{"ARGON2_MEMORY_KIB", func(v int) { memoryKiB = uint32(v) }, 8},
		{"ARGON2_TIME", func(v int) { timeCost = uint32(v) }, 1},
		{"ARGON2_THREADS", func(v int) { threads = uint8(v) }, 1},
	} {
		v, ok := lookup(f.name)
		if !ok || v == "" {
			continue
		}
		n, perr := strconv.Atoi(v)
		if perr != nil || n < f.min || n > 1<<20 || (f.name == "ARGON2_THREADS" && n > 255) {
			err = errors.Join(err, fmt.Errorf("config: %s %q is not a valid value", f.name, v))
			continue
		}
		f.dst(n)
	}
	return memoryKiB, timeCost, threads, err
}
