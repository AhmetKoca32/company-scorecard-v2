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
)

// Actor is who asks. Both ids come from the session, never from the request.
type Actor struct{ UserID, OrganizationID string }

// Profile is what the identity module knows of an actor.
type Profile struct {
	UserName, OrganizationName string
	Role                       domain.Role
	TimeZone                   string // IANA name as stored, empty when the organization has none
}

// Actors reads an actor's profile inside the actor's organization, or ErrActorUnknown.
type Actors interface {
	Profile(ctx context.Context, a Actor) (Profile, error)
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
	// QuoteByRequest finds what a user's earlier request opened, or ErrNoRow.
	QuoteByRequest(ctx context.Context, a Actor, requestKey string) (Quote, error)
	// OpenQuotes lists open quotes, newest first: one user's, or all when responsibleID is empty.
	OpenQuotes(ctx context.Context, orgID, responsibleID string) ([]Quote, error)
	// OpenTotal adds up every open quote of the organization.
	OpenTotal(ctx context.Context, orgID string) (OpenTotal, error)
}

// TitleKeys gives the form titles are compared in.
type TitleKeys interface{ Key(title string) []byte }

// Attempts records requests that named a customer the organization does not have.
type Attempts interface {
	UnknownCustomer(ctx context.Context, a Actor, customerID string) error
}

// Clock is the time source.
type Clock interface{ Now() time.Time }

// IDs makes identifiers.
type IDs interface {
	New(now time.Time) (string, error)
}
