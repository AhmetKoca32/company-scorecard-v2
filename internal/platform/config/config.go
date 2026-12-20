// Package config reads the service configuration from the environment.
package config

import (
	"errors"
	"fmt"
	"strconv"
)

// Config is the runtime configuration of the API service.
type Config struct {
	// Addr is the listen address, for example ":8080".
	Addr string
	// DatabaseURL is the PostgreSQL connection string.
	DatabaseURL string
}

// ErrMissing is returned when a required variable is unset.
var ErrMissing = errors.New("config: required variable missing")

// Load builds a Config from a lookup function (os.LookupEnv in production).
func Load(lookup func(string) (string, bool)) (Config, error) {
	cfg := Config{Addr: ":8080"}
	if v, ok := lookup("API_PORT"); ok && v != "" {
		port, err := strconv.Atoi(v)
		if err != nil || port < 1 || port > 65535 {
			return Config{}, fmt.Errorf("config: API_PORT %q is not a valid port", v)
		}
		cfg.Addr = ":" + v
	}
	url, ok := lookup("DATABASE_URL")
	if !ok || url == "" {
		return Config{}, fmt.Errorf("%w: DATABASE_URL", ErrMissing)
	}
	cfg.DatabaseURL = url
	return cfg, nil
}
