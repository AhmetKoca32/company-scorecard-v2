package infra

import (
	"context"

	"github.com/AhmetKoca32/company-scorecard-v2/internal/platform/clock"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/platform/eventlog"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/quotes/app"
)

// Kinds of the events this module writes.
const (
	EventQuoteOpened     = "quote_opened"
	EventUnknownCustomer = "unknown_customer_ref"
	EventUnknownQuote    = "unknown_quote_ref"
	EventQuoteSent       = "quote_sent"
	EventQuoteRevised    = "quote_revised"
	EventQuoteClosed     = "quote_closed"
	EventQuoteWinUndone  = "quote_win_undone"
)

// Attempts implements app.Attempts on the event log.
type Attempts struct {
	log   *eventlog.Writer
	clock clock.Clock
}

// NewAttempts binds the port.
func NewAttempts(w *eventlog.Writer, c clock.Clock) Attempts { return Attempts{log: w, clock: c} }

// UnknownCustomer writes who asked for which customer id. Customers are never deleted, so the screens
// do not send such an id.
func (x Attempts) UnknownCustomer(ctx context.Context, a app.Actor, customerID string) error {
	return x.log.Append(ctx, eventlog.Entry{OccurredAt: x.clock.Now(), TenantID: a.OrganizationID, ActorID: a.UserID,
		Kind: EventUnknownCustomer, Subject: customerID})
}

// UnknownQuote writes who asked for which quote id.
func (x Attempts) UnknownQuote(ctx context.Context, a app.Actor, quoteID string) error {
	return x.log.Append(ctx, eventlog.Entry{OccurredAt: x.clock.Now(), TenantID: a.OrganizationID, ActorID: a.UserID,
		Kind: EventUnknownQuote, Subject: quoteID})
}
