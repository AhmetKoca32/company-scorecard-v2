package app

import (
	"context"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/AhmetKoca32/company-scorecard-v2/internal/jobs/domain"
)

// newYear is 31 December 23:30 UTC: already January 2027 in Istanbul, still December in New York.
var newYear = time.Date(2026, 12, 31, 23, 30, 0, 0, time.UTC)

const (
	key      = "10000000-0000-4000-8000-000000000001"
	jobID    = "20000000-0000-4000-8000-000000000001"
	quoteID  = "30000000-0000-4000-8000-000000000001"
	customer = "40000000-0000-4000-8000-000000000001"
)

var actor = Actor{UserID: "u1", OrganizationID: "o1"}

// fakes are every port of the service. calls lists what was asked of them, in order.
type fakes struct {
	profile Profile
	calls   []string
	job     *Job // the one stored job
	plan    Plan
	byKey   *Job
	change  *Change
	quote   Quote
	listed  []ListedJob
	opened  []NewJob
	changes []NewChange
	taken   bool // the next write finds its key there
	from    Month
	to      Month
	only    string
}

func (f *fakes) call(name string) { f.calls = append(f.calls, name) }

func (f *fakes) Profile(context.Context, Actor) (Profile, error) {
	f.call("profile")
	return f.profile, nil
}
func (f *fakes) Names(_ context.Context, _ Actor, ids []string) (map[string]string, error) {
	out := map[string]string{}
	for _, id := range ids {
		out[id] = "Ad " + id
	}
	return out, nil
}
func (f *fakes) UnknownJob(context.Context, Actor, string) error { f.call("unknown"); return nil }
func (f *fakes) Now() time.Time                                  { return newYear }
func (f *fakes) New(time.Time) (string, error)                   { return jobID, nil }
func (f *fakes) Atomically(ctx context.Context, _ string, fn func(context.Context) error) error {
	f.call("begin")
	return fn(ctx)
}

func (f *fakes) See(_ context.Context, _ Actor, id string) error {
	f.call("see")
	if id != f.quote.ID {
		return ErrQuoteNotFound
	}
	return nil
}
func (f *fakes) SeeCustomer(_ context.Context, _ Actor, id string) error {
	f.call("customer")
	if id != customer {
		return ErrCustomerNotFound
	}
	return nil
}
func (f *fakes) Lock(context.Context, Actor, string) (Quote, error) {
	f.call("lock quote")
	return f.quote, nil
}
func (f *fakes) Win(context.Context, Actor, SeenQuote, string, string) (Quote, bool, error) {
	f.call("win")
	return f.quote, false, nil
}

// UndoWin runs the checks where the quotes module does.
func (f *fakes) UndoWin(ctx context.Context, _ Actor, _ SeenQuote, _ string, seen, state func(context.Context) error) (Quote, bool, error) {
	f.call("undo")
	if err := seen(ctx); err != nil {
		return Quote{}, false, err
	}
	return f.quote, false, state(ctx)
}
func (f *fakes) CustomerTitles(context.Context, Actor, []string) (map[string]string, error) {
	return map[string]string{customer: "Aras"}, nil
}
func (f *fakes) Numbers(context.Context, Actor, []string) (map[string]string, error) {
	return map[string]string{quoteID: "TKF-2027-001"}, nil
}

func text(s string) (out, code string) {
	if s = strings.TrimSpace(s); s == "" {
		return s, domain.CodeRequired
	}
	return s, ""
}
func (f *fakes) Title(s string) (title, code string)   { return text(s) }
func (f *fakes) Reason(s string) (reason, code string) { return text(s) }

func (f *fakes) Open(_ context.Context, n NewJob) (Job, error) {
	f.call("open")
	if f.taken {
		f.taken = false
		return Job{}, ErrTaken
	}
	f.opened = append(f.opened, n)
	return Job{ID: n.ID, Seq: 7}, nil
}
func found[T any](v *T) (T, error) {
	if v == nil {
		var none T
		return none, ErrNoRow
	}
	return *v, nil
}
func (f *fakes) ByRequest(context.Context, Actor, string) (Job, error) { return found(f.byKey) }
func (f *fakes) Job(_ context.Context, _, only, _ string) (Job, error) {
	f.call("job")
	f.only = only
	return found(f.job)
}
func (f *fakes) LockJob(context.Context, string, string) (Job, error) {
	f.call("lock job")
	return found(f.job)
}
func (f *fakes) ActiveOf(context.Context, string, string) (Job, error) { return found(f.job) }
func (f *fakes) CancelledBy(context.Context, Actor, string, string) (Job, error) {
	return Job{}, ErrNoRow
}
func (f *fakes) Plan(context.Context, string, string, int) (Plan, error) { return f.plan, nil }
func (f *fakes) Collected(context.Context, string, string) (bool, error) {
	f.call("collected")
	return false, nil
}
func (f *fakes) Change(_ context.Context, c NewChange) error {
	f.call("change")
	if f.taken {
		return ErrTaken
	}
	f.changes = append(f.changes, c)
	return nil
}
func (f *fakes) ChangeByRequest(context.Context, Actor, string, string) (Change, error) {
	return found(f.change)
}
func (f *fakes) LastChange(context.Context, string, string) (Change, error) { return found(f.change) }
func (f *fakes) List(_ context.Context, _, only string, _ JobStatus, from, to Month) ([]ListedJob, error) {
	f.only, f.from, f.to = only, from, to
	return f.listed, nil
}

func month(t *testing.T, s string) Month {
	t.Helper()
	m, ok := domain.ParseMonth(s)
	if !ok {
		t.Fatalf("month %q", s)
	}
	return m
}

func setup(t *testing.T, role domain.Role) (*Service, *fakes) {
	t.Helper()
	f := &fakes{profile: Profile{Role: role, TimeZone: "Europe/Istanbul"}, quote: Quote{ID: quoteID, Number: "TKF-2027-001", CustomerID: customer, Title: "Depo", Amount: 10_000, Version: 2, Won: true}}
	s, err := NewService(Deps{Store: f, Transactions: f, Quotes: f, Actors: f, Attempts: f, Clock: f, IDs: f, Log: slog.New(slog.DiscardHandler)})
	if err != nil {
		t.Fatal(err)
	}
	return s, f
}
