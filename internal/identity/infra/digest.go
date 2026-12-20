package infra

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"

	"github.com/AhmetKoca32/company-scorecard-v2/internal/identity/app"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/platform/clock"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/platform/eventlog"
)

// Digester shortens a normalized e-mail to a keyed digest: the first 16 bytes of an
// HMAC-SHA256, in hex. A plain hash would fall to a dictionary of addresses; the key is secret.
type Digester struct{ key []byte }

// NewDigester returns a Digester keyed with key (LOG_HMAC_KEY).
func NewDigester(key []byte) *Digester { return &Digester{key: key} }

// Digest returns 32 hex characters.
func (d *Digester) Digest(email string) string {
	m := hmac.New(sha256.New, d.key)
	m.Write([]byte(email))
	return hex.EncodeToString(m.Sum(nil)[:16])
}

// AuditLog adapts the platform event log to the identity EventLog port.
type AuditLog struct {
	w *eventlog.Writer
	d *Digester
	c clock.Clock
}

// NewAuditLog builds the adapter.
func NewAuditLog(w *eventlog.Writer, d *Digester, c clock.Clock) *AuditLog {
	return &AuditLog{w: w, d: d, c: c}
}

// Record stores the event with the e-mail replaced by its digest.
func (a *AuditLog) Record(ctx context.Context, e app.Event) error {
	subject := e.Subject
	if subject == "" && e.Email != "" { // events without an address (refresh reuse, rate limit) have no subject
		subject = a.d.Digest(e.Email)
	}
	if err := a.w.Append(ctx, eventlog.Entry{
		OccurredAt: a.c.Now(), TenantID: e.TenantID, ActorID: e.ActorID, Kind: e.Kind, Subject: subject, IP: e.IP,
	}); err != nil {
		return fmt.Errorf("audit: %w", err)
	}
	return nil
}
