// Package app holds the commands and queries on customers and quotes. Every one of them reads the
// actor's role first and works inside the actor's own organization.
package app

import (
	"context"
	"errors"
	"time"

	"github.com/AhmetKoca32/company-scorecard-v2/internal/quotes/domain"
)

// Errors of the commands and queries.
var (
	// ErrActorUnknown: the session's user is not (or no longer) one of its organization's.
	ErrActorUnknown = errors.New("quotes: actor unknown")
	// ErrForbidden: the actor's role may not do this.
	ErrForbidden = errors.New("quotes: role may not do this")
	// ErrCustomerNotFound: the organization has no such customer. A customer of another organization
	// gives the same error.
	ErrCustomerNotFound = errors.New("quotes: customer not found")
	// ErrQuoteNotFound: the actor sees no such quote. It is the same for a missing one, another
	// organization's and, for sales, a colleague's.
	ErrQuoteNotFound = errors.New("quotes: quote not found")
	// ErrQuoteChanged: the quote is no longer as the actor's screen showed it; nothing was written.
	ErrQuoteChanged = errors.New("quotes: quote changed meanwhile")
	// ErrInvalidTransition: the quote's state does not allow this; nothing was written.
	ErrInvalidTransition = errors.New("quotes: state does not allow this")
	// ErrBadRequestKey: the request carries no usable idempotency key.
	ErrBadRequestKey = errors.New("quotes: bad request key")

	// ErrTaken: a row with this request key or this title is already there; nothing was written.
	ErrTaken = errors.New("quotes: already stored")
	// ErrNoRow: the store holds no such row.
	ErrNoRow = errors.New("quotes: no such row")
)

// Types of the domain that callers of this package see.
type (
	CustomerFields  = domain.CustomerFields
	Customer        = domain.Customer
	QuoteFields     = domain.QuoteFields
	Quote           = domain.Quote
	Summary         = domain.Summary
	ValidationError = domain.ValidationError
	Money           = domain.Money
	QuoteStatus     = domain.QuoteStatus
	Operation       = domain.Operation
	Change          = domain.Change
	RevisionFields  = domain.RevisionFields
	CloseFields     = domain.CloseFields
	LossReason      = domain.LossReason
	Record          = domain.Record
	WinRate         = domain.WinRate
	Quarter         = domain.Quarter
)

// Actor is who asks. Both ids come from the session, never from the request.
type Actor struct{ UserID, OrganizationID string }

// Profile is what the identity module knows of an actor.
type Profile struct {
	UserName, OrganizationName string
	Role                       domain.Role
	TimeZone                   string // IANA name as stored, empty when the organization has none
}

// Actors reads users inside the actor's organization.
type Actors interface {
	// Profile reads the actor, or gives ErrActorUnknown.
	Profile(ctx context.Context, a Actor) (Profile, error)
	// Names gives the names of the organization's users among ids.
	Names(ctx context.Context, a Actor, ids []string) (map[string]string, error)
}

// NewCustomer is a customer to store.
type NewCustomer struct {
	Customer
	TitleKey   []byte
	RequestKey string
	Actor      Actor
	At         time.Time
}

// NewQuote is a quote to store with its first revision. The store gives it its number.
type NewQuote struct {
	ID string
	domain.QuoteFields
	Year       int
	RequestKey string
	Actor      Actor
	At         time.Time
}

// NewChange is a change of a quote to store. Change.Version is the version the quote gets.
type NewChange struct {
	Change
	QuoteID    string
	Number     string
	Revision   RevisionFields // of a revision, else zero
	RequestKey string
	Actor      Actor
}

// Revision is one link of a quote's chain.
type Revision struct {
	Rev        int
	Amount     Money
	ValidUntil time.Time
	Note       string // empty on R0
	AuthorID   string
	CreatedAt  time.Time
}

// History is what a quote went through, both parts oldest first.
type History struct {
	Revisions []Revision
	Changes   []Change
}

// ClosedQuote is a concluded quote and when it was concluded.
type ClosedQuote struct {
	Quote
	ClosedAt time.Time
}

// Store keeps customers and quotes. Every method works inside the organization it is given.
type Store interface {
	// AddCustomer stores c. ErrTaken when the request key or the title is there already.
	AddCustomer(ctx context.Context, c NewCustomer) error
	// CustomerByRequest finds what a user's earlier request stored, or ErrNoRow.
	CustomerByRequest(ctx context.Context, a Actor, requestKey string) (Customer, error)
	// CustomerByTitle finds a customer by its title key, or ErrNoRow.
	CustomerByTitle(ctx context.Context, orgID string, titleKey []byte) (Customer, error)
	Customers(ctx context.Context, orgID string) ([]Customer, error)

	// OpenQuote stores q, its number, its revision R0 and the opening event, all or nothing.
	// ErrCustomerNotFound when the organization has no such customer; ErrTaken when the request key is
	// there already.
	OpenQuote(ctx context.Context, q NewQuote) error
	// QuoteByRequest finds what a user's earlier request opened, as it was opened (R0), or ErrNoRow.
	QuoteByRequest(ctx context.Context, a Actor, requestKey string) (Quote, error)
	// OpenQuotes lists open quotes, newest first: one user's, or all when responsibleID is empty.
	OpenQuotes(ctx context.Context, orgID, responsibleID string) ([]Quote, error)
	// OpenTotal adds up every open quote of the organization.
	OpenTotal(ctx context.Context, orgID string) (OpenTotal, error)

	// Quote finds a quote in any state, or ErrNoRow: the organization's, and one user's when
	// responsibleID is not empty.
	Quote(ctx context.Context, orgID, responsibleID, id string) (Quote, error)
	// LockQuote is Quote inside tenant.Atomically: it waits for a concurrent change of the quote and keeps
	// others out until the transaction ends.
	LockQuote(ctx context.Context, orgID, responsibleID, id string) (Quote, error)
	// CustomerTitles gives the titles of the organization's customers among ids.
	CustomerTitles(ctx context.Context, orgID string, ids []string) (map[string]string, error)
	// QuoteNumbers gives the visible ids of the organization's quotes among ids.
	QuoteNumbers(ctx context.Context, orgID string, ids []string) (map[string]string, error)
	// History reads how q came to be as it is: nothing that happened after q was read is in it.
	History(ctx context.Context, orgID string, q Quote) (History, error)
	// ChangeQuote stores c, its revision if it has one and its event, all or nothing. ErrTaken when the
	// quote is not at the version before c's, or the request key is there already.
	ChangeQuote(ctx context.Context, c NewChange) error
	// ChangeByRequest finds what a user's earlier request did to the quote, or ErrNoRow. The revision is
	// the one the request added, else zero.
	ChangeByRequest(ctx context.Context, a Actor, quoteID, requestKey string) (Change, RevisionFields, error)
	// ClosedQuotes lists the quotes concluded from one instant to before another, the last first: one
	// user's, or all when responsibleID is empty.
	ClosedQuotes(ctx context.Context, orgID, responsibleID string, from, to time.Time) ([]ClosedQuote, error)
	// FirstClosed is when the first of them was ever concluded, or ErrNoRow.
	FirstClosed(ctx context.Context, orgID, responsibleID string) (time.Time, error)
}

// JobRef is the active job of a quote. Version is the job's own.
type JobRef struct {
	ID, Number string
	Version    int
}

// Jobs answers for the jobs module, which this one never asks to change anything.
type Jobs interface {
	// ActiveJob gives the job of a quote; false when it has none.
	ActiveJob(ctx context.Context, a Actor, quoteID string) (JobRef, bool, error)
}

// TitleKeys gives the form titles are compared in.
type TitleKeys interface{ Key(title string) []byte }

// Attempts records requests that named a customer or a quote the actor cannot see.
type Attempts interface {
	UnknownCustomer(ctx context.Context, a Actor, customerID string) error
	UnknownQuote(ctx context.Context, a Actor, quoteID string) error
}

// Clock is the time source.
type Clock interface{ Now() time.Time }

// IDs makes identifiers.
type IDs interface {
	New(now time.Time) (string, error)
}
