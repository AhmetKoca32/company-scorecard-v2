package app_test

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/AhmetKoca32/company-scorecard-v2/internal/platform/clock"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/quotes/app"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/quotes/domain"
)

type actors struct {
	p   app.Profile
	err error
}

func (f *actors) Names(_ context.Context, _ app.Actor, ids []string) (map[string]string, error) {
	out := map[string]string{}
	for _, id := range ids {
		out[id] = "Ad " + id
	}
	return out, f.err
}

func (f *actors) Profile(context.Context, app.Actor) (app.Profile, error) { return f.p, f.err }

// store is an in-memory Store for one organization.
type store struct {
	customers []app.NewCustomer
	quotes    []app.NewQuote
	changes   []app.NewChange
	calls     int
	err       error
	// race runs once inside the next write, as a concurrent request would.
	race func()
	// asked is the responsibleID the last list was filtered by.
	asked string
}

func (s *store) raced() {
	if f := s.race; f != nil {
		s.race = nil
		f()
	}
}

func (s *store) AddCustomer(_ context.Context, c app.NewCustomer) error {
	s.calls++
	s.raced()
	for _, x := range s.customers {
		if bytes.Equal(x.TitleKey, c.TitleKey) || (x.RequestKey == c.RequestKey && x.Actor == c.Actor) {
			return app.ErrTaken
		}
	}
	s.customers = append(s.customers, c)
	return s.err
}

func (s *store) CustomerByRequest(_ context.Context, a app.Actor, key string) (app.Customer, error) {
	s.calls++
	for _, x := range s.customers {
		if x.RequestKey == key && x.Actor == a {
			return x.Customer, nil
		}
	}
	return app.Customer{}, app.ErrNoRow
}

func (s *store) CustomerByTitle(_ context.Context, _ string, key []byte) (app.Customer, error) {
	for _, x := range s.customers {
		if bytes.Equal(x.TitleKey, key) {
			return x.Customer, nil
		}
	}
	return app.Customer{}, app.ErrNoRow
}

func (s *store) Customers(context.Context, string) ([]app.Customer, error) {
	s.calls++
	out := []app.Customer{}
	for _, x := range s.customers {
		out = append(out, x.Customer)
	}
	return out, s.err
}

func (s *store) OpenQuote(_ context.Context, q app.NewQuote) error {
	s.calls++
	s.raced()
	if s.err != nil {
		return s.err
	}
	known := false
	for _, c := range s.customers {
		known = known || c.ID == q.CustomerID
	}
	if !known {
		return app.ErrCustomerNotFound
	}
	for _, x := range s.quotes {
		if x.RequestKey == q.RequestKey && x.Actor == q.Actor {
			return app.ErrTaken
		}
	}
	s.quotes = append(s.quotes, q)
	return nil
}

func (s *store) quote(i int) app.Quote {
	q := s.quotes[i]
	until, _ := time.Parse(domain.DateLayout, q.ValidUntil)
	return app.Quote{ID: q.ID, Title: q.Title, Year: q.Year, Seq: i + 1, CustomerID: q.CustomerID, Amount: q.Amount,
		Status: domain.StatusDraft, ResponsibleID: q.Actor.UserID, ValidUntil: until, CreatedAt: q.At}
}

// present is quote i after its changes.
func (s *store) present(i int) app.Quote {
	q := s.quote(i)
	for _, c := range s.changes {
		if c.QuoteID != q.ID {
			continue
		}
		q.Status, q.Version, q.Rev = c.To, c.Version, c.Rev
		if c.Operation == domain.OpRevise {
			q.Amount = c.Revision.Amount
			q.ValidUntil, _ = time.Parse(domain.DateLayout, c.Revision.ValidUntil)
		}
	}
	return q
}

func (s *store) Quote(_ context.Context, _, responsible, id string) (app.Quote, error) {
	s.calls++
	s.asked = responsible
	for i, x := range s.quotes {
		if x.ID == id && (responsible == "" || x.Actor.UserID == responsible) {
			return s.present(i), s.err
		}
	}
	return app.Quote{}, app.ErrNoRow
}

func (s *store) LockQuote(ctx context.Context, org, responsible, id string) (app.Quote, error) {
	return s.Quote(ctx, org, responsible, id)
}

func (s *store) CustomerTitles(_ context.Context, _ string, ids []string) (map[string]string, error) {
	s.calls++
	out := map[string]string{}
	for _, c := range s.customers {
		if slices.Contains(ids, c.ID) {
			out[c.ID] = c.Title
		}
	}
	return out, s.err
}

func (s *store) QuoteNumbers(_ context.Context, _ string, ids []string) (map[string]string, error) {
	s.calls++
	out := map[string]string{}
	for i, q := range s.quotes {
		if slices.Contains(ids, q.ID) {
			out[q.ID] = s.quote(i).Number()
		}
	}
	return out, s.err
}

// jobs answers for the jobs module: the active job of each quote.
type jobs struct {
	active map[string]app.JobRef
	err    error
}

func (f *jobs) ActiveJob(_ context.Context, _ app.Actor, quoteID string) (app.JobRef, bool, error) {
	j, ok := f.active[quoteID]
	return j, ok, f.err
}

func (s *store) History(_ context.Context, _ string, q app.Quote) (app.History, error) {
	var h app.History
	for i, x := range s.quotes {
		if x.ID == q.ID {
			first := s.quote(i)
			h.Revisions = append(h.Revisions, app.Revision{Amount: first.Amount, ValidUntil: first.ValidUntil, AuthorID: x.Actor.UserID, CreatedAt: x.At})
		}
	}
	for _, c := range s.changes {
		if c.QuoteID != q.ID {
			continue
		}
		h.Changes = append(h.Changes, c.Change)
		if c.Operation == domain.OpRevise {
			until, _ := time.Parse(domain.DateLayout, c.Revision.ValidUntil)
			h.Revisions = append(h.Revisions, app.Revision{Rev: c.Rev, Amount: c.Revision.Amount, ValidUntil: until, Note: c.Revision.Note, AuthorID: c.ActorID, CreatedAt: c.At})
		}
	}
	return h, s.err
}

func (s *store) ChangeQuote(_ context.Context, c app.NewChange) error {
	s.calls++
	s.raced()
	if s.err != nil {
		return s.err
	}
	for i, x := range s.quotes {
		if x.ID == c.QuoteID && s.present(i).Version != c.Version-1 {
			return app.ErrTaken
		}
	}
	s.changes = append(s.changes, c)
	return nil
}

func (s *store) ChangeByRequest(_ context.Context, a app.Actor, id, key string) (app.Change, app.RevisionFields, error) {
	s.calls++
	for _, c := range s.changes {
		if c.QuoteID == id && c.RequestKey == key && c.Actor == a {
			return c.Change, c.Revision, nil
		}
	}
	return app.Change{}, app.RevisionFields{}, app.ErrNoRow
}

func (s *store) ClosedQuotes(_ context.Context, _, responsible string, from, to time.Time) ([]app.ClosedQuote, error) {
	s.calls++
	s.asked = responsible
	var out []app.ClosedQuote
	for i := len(s.quotes) - 1; i >= 0; i-- {
		q := s.present(i)
		for _, c := range s.changes {
			if c.QuoteID == q.ID && c.Version == q.Version && c.To.Concluded() && !c.At.Before(from) && c.At.Before(to) && (responsible == "" || q.ResponsibleID == responsible) {
				out = append(out, app.ClosedQuote{Quote: q, ClosedAt: c.At})
			}
		}
	}
	return out, s.err
}

func (s *store) FirstClosed(_ context.Context, _, responsible string) (time.Time, error) {
	for i := range s.quotes {
		q := s.present(i)
		for _, c := range s.changes {
			if c.QuoteID == q.ID && c.Version == q.Version && c.To.Concluded() && (responsible == "" || c.Actor.UserID == responsible) {
				return c.At, s.err
			}
		}
	}
	return time.Time{}, app.ErrNoRow
}

func (s *store) QuoteByRequest(_ context.Context, a app.Actor, key string) (app.Quote, error) {
	s.calls++
	for i, x := range s.quotes {
		if x.RequestKey == key && x.Actor == a {
			return s.quote(i), nil
		}
	}
	return app.Quote{}, app.ErrNoRow
}

func (s *store) OpenQuotes(_ context.Context, _, responsible string) ([]app.Quote, error) {
	s.calls++
	s.asked = responsible
	var out []app.Quote
	for i := len(s.quotes) - 1; i >= 0; i-- {
		if q := s.present(i); !q.Status.Concluded() && (responsible == "" || q.ResponsibleID == responsible) {
			out = append(out, q)
		}
	}
	return out, s.err
}

func (s *store) OpenTotal(context.Context, string) (app.OpenTotal, error) {
	return app.OpenTotal{}, s.err
}

type titleKeys struct{}

func (titleKeys) Key(t string) []byte { return []byte(strings.ToLower(t)) }

type attempts struct{ ids, quotes []string }

func (f *attempts) UnknownQuote(_ context.Context, a app.Actor, id string) error {
	f.quotes = append(f.quotes, a.UserID+" "+id)
	return nil
}

func (f *attempts) UnknownCustomer(_ context.Context, a app.Actor, id string) error {
	f.ids = append(f.ids, a.UserID+" "+id)
	return nil
}

type ids struct{ n int }

func (i *ids) New(time.Time) (string, error) {
	i.n++
	return fmt.Sprintf("00000000-0000-7000-8000-%012d", i.n), nil
}

type world struct {
	svc      *app.Service
	actors   *actors
	store    *store
	jobs     *jobs
	attempts *attempts
	clock    *clock.Fake
	logs     *bytes.Buffer
}

// newYear is already January in Istanbul.
var newYear = time.Date(2026, 12, 31, 23, 30, 0, 0, time.UTC)

func newWorld(t *testing.T, role domain.Role) *world {
	t.Helper()
	w := &world{actors: &actors{p: app.Profile{UserName: "Ayşe", OrganizationName: "Acme", Role: role}}, store: &store{}, jobs: &jobs{active: map[string]app.JobRef{}},
		attempts: &attempts{}, clock: clock.NewFake(newYear), logs: &bytes.Buffer{}}
	svc, err := app.NewService(app.Deps{Store: w.store, Actors: w.actors, Jobs: w.jobs, TitleKeys: titleKeys{}, Attempts: w.attempts,
		Clock: w.clock, IDs: &ids{}, Log: slog.New(slog.NewTextHandler(w.logs, nil))})
	if err != nil {
		t.Fatal(err)
	}
	w.svc = svc
	return w
}

var actor = app.Actor{UserID: "u1", OrganizationID: "o1"}

// key makes a request key.
func key(n int) string { return fmt.Sprintf("10000000-0000-4000-8000-%012d", n) }
