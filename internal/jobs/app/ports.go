// Package app holds the commands and queries on jobs and their revenue plans. Winning a quote, undoing
// the win and opening a job for a won quote are commands of this package too: they change a quote and a
// job together, the quote through the Quotes port, in one transaction.
package app

import (
	"context"
	"errors"
	"time"

	"github.com/AhmetKoca32/company-scorecard-v2/internal/jobs/domain"
)

// Errors of the commands and queries.
var (
	// ErrActorUnknown: the session's user is not (or no longer) one of its organization's.
	ErrActorUnknown = errors.New("jobs: actor unknown")
	// ErrForbidden: the actor's role may not do this.
	ErrForbidden = errors.New("jobs: role may not do this")
	// ErrBadRequestKey: the request carries no usable idempotency key.
	ErrBadRequestKey = errors.New("jobs: bad request key")
	// ErrBadView: the request names no view of the list.
	ErrBadView = errors.New("jobs: bad view")
	// ErrJobNotFound: the actor sees no such job. It is the same for a missing one, another
	// organization's and, for sales, a colleague's or one without a quote.
	ErrJobNotFound = errors.New("jobs: job not found")
	// ErrQuoteNotFound and ErrCustomerNotFound are the quotes module's answers to the same question.
	ErrQuoteNotFound    = errors.New("jobs: quote not found")
	ErrCustomerNotFound = errors.New("jobs: customer not found")
	// ErrJobChanged: the job is no longer as the actor's screen showed it; nothing was written.
	ErrJobChanged = errors.New("jobs: job changed meanwhile")
	// ErrQuoteChanged: the same for the quote, or for whether and how it has a job.
	ErrQuoteChanged = errors.New("jobs: quote changed meanwhile")
	// ErrSavedEarlier: this request key opened a job before, with other content.
	ErrSavedEarlier = errors.New("jobs: another job was stored with this key")
	// ErrNotAllowed: the state of the quote or the job does not allow this; nothing was written.
	ErrNotAllowed = errors.New("jobs: state does not allow this")
	// ErrCollected: a line of the job's plan has been collected; nothing was written.
	ErrCollected = errors.New("jobs: job has a collected line")

	// ErrTaken: a row with this request key is already there, or the job is not at the version before
	// the change's; nothing was written.
	ErrTaken = errors.New("jobs: already stored")
	// ErrNoRow: the store holds no such row.
	ErrNoRow = errors.New("jobs: no such row")
)

// Types of the domain that callers of this package see.
type (
	Job             = domain.Job
	JobStatus       = domain.JobStatus
	Line            = domain.Line
	Month           = domain.Month
	MonthTotal      = domain.MonthTotal
	Money           = domain.Money
	Operation       = domain.Operation
	PlanFields      = domain.PlanFields
	LineFields      = domain.LineFields
	Template        = domain.Template
	FieldError      = domain.FieldError
	ValidationError = domain.ValidationError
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

// SeenQuote names the quote a request is about, the version of it the user was looking at, and the
// client's idempotency key.
type SeenQuote struct {
	QuoteID    string
	Version    int
	RequestKey string
}

// Quote is what a job takes from its quote.
type Quote struct {
	ID, Number, CustomerID, Title, ResponsibleID string
	Rev                                          int
	Amount                                       Money
	Version                                      int
	Won                                          bool
}

// Quotes is the quotes module. Its refusals come as this package's errors. Win, UndoWin and Lock run
// inside Transactions.Atomically and see and change what the transaction does; the rest run outside.
type Quotes interface {
	// See gives ErrQuoteNotFound for a quote the actor does not see, and records the attempt.
	See(ctx context.Context, a Actor, quoteID string) error
	// SeeCustomer does the same for a customer the organization does not have.
	SeeCustomer(ctx context.Context, a Actor, customerID string) error
	// Lock reads a quote and keeps its other changes out until the end of the transaction.
	Lock(ctx context.Context, a Actor, quoteID string) (Quote, error)
	// Win concludes a quote as won. repeated: this request did so before, and nothing was written.
	Win(ctx context.Context, a Actor, in SeenQuote, reason, note string) (q Quote, repeated bool, err error)
	// UndoWin takes a win back. seen and state are run among the quote's own checks, each in its place.
	UndoWin(ctx context.Context, a Actor, in SeenQuote, reason string, seen, state func(context.Context) error) (q Quote, repeated bool, err error)
	CustomerTitles(ctx context.Context, a Actor, ids []string) (map[string]string, error)
	Numbers(ctx context.Context, a Actor, quoteIDs []string) (map[string]string, error)
	// Title and Reason give a text as it is stored and the code of the first rule it breaks, or "".
	Title(s string) (title, code string)
	Reason(s string) (reason, code string)
}

// Transactions runs fn in one transaction of the organization, which every store of this service joins.
type Transactions interface {
	Atomically(ctx context.Context, orgID string, fn func(context.Context) error) error
}

// Plan is a plan to store or a stored one.
type Plan struct {
	Template Template
	Lines    []Line // in the order of their months
}

// NewJob is a job to store with its first plan. The store gives it its number.
type NewJob struct {
	ID, CustomerID, Title string
	Quote                 *Quote // nil for a job without one
	Amount                Money
	Plan                  Plan
	RequestKey            string
	Actor                 Actor
	At                    time.Time
}

// NewChange is a change of a job to store. Job is the job as it was read.
type NewChange struct {
	Job         Job
	QuoteNumber string // empty for a job without a quote
	Operation   Operation
	Plan        Plan   // of a new plan
	Reason      string // of a cancellation
	RequestKey  string
	Actor       Actor
	At          time.Time
}

// Change is a stored change of a job.
type Change struct {
	Version   int
	Operation Operation
	PlanNo    int
	Reason    string
	ActorID   string
	At        time.Time
}

// ListedJob is a job with what a row of the list says of its plan.
type ListedJob struct {
	Job
	First, Last Month
	Lines       int
	// Near are the lines of the months the list was asked for.
	Near []Line
}

// Store keeps jobs. Every method works inside the organization it is given.
type Store interface {
	// Open stores a job, its number, its first plan and the event, all or nothing. ErrTaken when the
	// request key is there already.
	Open(ctx context.Context, j NewJob) (Job, error)
	// ByRequest finds what a user's earlier request opened, or ErrNoRow.
	ByRequest(ctx context.Context, a Actor, requestKey string) (Job, error)
	// Job finds a job in any state, or ErrNoRow: the organization's, and one user's when responsibleID
	// is not empty.
	Job(ctx context.Context, orgID, responsibleID, id string) (Job, error)
	// LockJob is Job inside a transaction: other changes of the job wait for its end.
	LockJob(ctx context.Context, orgID, id string) (Job, error)
	// ActiveOf finds the active job of a quote, or ErrNoRow.
	ActiveOf(ctx context.Context, orgID, quoteID string) (Job, error)
	// CancelledBy finds the job of a quote that a user's earlier request cancelled, or ErrNoRow.
	CancelledBy(ctx context.Context, a Actor, quoteID, requestKey string) (Job, error)
	// Plan reads one of a job's plans.
	Plan(ctx context.Context, orgID, jobID string, planNo int) (Plan, error)
	// Collected reports whether a line of the job has been collected.
	Collected(ctx context.Context, orgID, jobID string) (bool, error)
	// Change stores a change, its plan if it has one and its event, all or nothing. ErrTaken when the
	// job is not at the version it was read with, or the request key is there already.
	Change(ctx context.Context, c NewChange) error
	// ChangeByRequest finds what a user's earlier request did to the job, or ErrNoRow.
	ChangeByRequest(ctx context.Context, a Actor, jobID, requestKey string) (Change, error)
	// LastChange finds the job's last change, or ErrNoRow.
	LastChange(ctx context.Context, orgID, jobID string) (Change, error)
	// List lists jobs in one state, the last opened first: one user's, or all when responsibleID is
	// empty. Each comes with its lines from one month to another, both included.
	List(ctx context.Context, orgID, responsibleID string, status JobStatus, from, to Month) ([]ListedJob, error)
}

// Attempts records requests that named a job the actor cannot see.
type Attempts interface {
	UnknownJob(ctx context.Context, a Actor, jobID string) error
}

// Clock is the time source.
type Clock interface{ Now() time.Time }

// IDs makes identifiers.
type IDs interface {
	New(now time.Time) (string, error)
}
