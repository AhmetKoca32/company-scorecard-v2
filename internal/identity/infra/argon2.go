package infra

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"

	"golang.org/x/crypto/argon2"

	"github.com/AhmetKoca32/company-scorecard-v2/internal/identity/app"
)

const (
	saltLen = 16
	keyLen  = 32
)

// Argon2Params are the Argon2id cost parameters.
type Argon2Params struct {
	MemoryKiB uint32
	Time      uint32
	Threads   uint8
}

// Argon2 hashes passwords with Argon2id and bounds how many hashes run at once: each one holds
// MemoryKiB of memory, so an unbounded burst would be a denial of service.
type Argon2 struct {
	p     Argon2Params
	sem   chan struct{}
	dummy string
}

// NewArgon2 builds a hasher and its dummy hash (made with the same parameters, so checks for
// unknown users cost the same).
func NewArgon2(p Argon2Params, maxConcurrent int) (*Argon2, error) {
	if maxConcurrent < 1 || p.MemoryKiB < 8 || p.Time < 1 || p.Threads < 1 {
		return nil, errors.New("argon2: invalid parameters")
	}
	a := &Argon2{p: p, sem: make(chan struct{}, maxConcurrent)}
	d, err := a.Hash(context.Background(), "dummy password for unknown accounts")
	if err != nil {
		return nil, err
	}
	a.dummy = d
	return a, nil
}

func (a *Argon2) acquire(ctx context.Context) error {
	select {
	case a.sem <- struct{}{}:
		return nil
	case <-ctx.Done():
		return app.ErrBusy
	}
}

func (a *Argon2) release() { <-a.sem }

// Hash returns the PHC-encoded Argon2id hash of password.
func (a *Argon2) Hash(ctx context.Context, password string) (string, error) {
	if err := a.acquire(ctx); err != nil {
		return "", err
	}
	defer a.release()
	salt := make([]byte, saltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("argon2: salt: %w", err)
	}
	key := argon2.IDKey([]byte(password), salt, a.p.Time, a.p.MemoryKiB, a.p.Threads, keyLen)
	enc := base64.RawStdEncoding
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, a.p.MemoryKiB, a.p.Time, a.p.Threads, enc.EncodeToString(salt), enc.EncodeToString(key)), nil
}

// Verify checks password against a PHC-encoded hash using the parameters stored in it.
func (a *Argon2) Verify(ctx context.Context, password, encoded string) (bool, error) {
	p, salt, want, err := decode(encoded)
	if err != nil {
		return false, err
	}
	if err := a.acquire(ctx); err != nil {
		return false, err
	}
	defer a.release()
	got := argon2.IDKey([]byte(password), salt, p.Time, p.MemoryKiB, p.Threads, uint32(len(want)))
	return subtle.ConstantTimeCompare(got, want) == 1, nil
}

// DummyHash returns the hash checked for unknown or disabled accounts.
func (a *Argon2) DummyHash() string { return a.dummy }

func decode(encoded string) (Argon2Params, []byte, []byte, error) {
	var p Argon2Params
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return p, nil, nil, errors.New("argon2: not an argon2id hash")
	}
	var version int
	if _, err := fmt.Sscanf(parts[2], "v=%d", &version); err != nil || version != argon2.Version {
		return p, nil, nil, errors.New("argon2: unsupported version")
	}
	var threads uint32
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &p.MemoryKiB, &p.Time, &threads); err != nil || threads == 0 || threads > 255 {
		return p, nil, nil, errors.New("argon2: bad parameters")
	}
	p.Threads = uint8(threads)
	enc := base64.RawStdEncoding
	salt, err := enc.DecodeString(parts[4])
	if err != nil {
		return p, nil, nil, errors.New("argon2: bad salt")
	}
	key, err := enc.DecodeString(parts[5])
	if err != nil || len(key) == 0 {
		return p, nil, nil, errors.New("argon2: bad key")
	}
	return p, salt, key, nil
}
