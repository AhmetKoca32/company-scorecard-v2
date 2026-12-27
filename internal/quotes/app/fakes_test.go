package app_test

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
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

func (f *actors) Profile(context.Context, app.Actor) (app.Profile, error) { return f.p, f.err }

// store is an in-memory Store for one organization.
type store struct {
	customers []app.NewCustomer
	quotes    []app.NewQuote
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
		if responsible == "" || s.quotes[i].Actor.UserID == responsible {
			out = append(out, s.quote(i))
		}
	}
	return out, s.err
}

func (s *store) OpenTotal(context.Context, string) (app.OpenTotal, error) {
	return app.OpenTotal{}, s.err
}

type titleKeys struct{}

func (titleKeys) Key(t string) []byte { return []byte(strings.ToLower(t)) }

type attempts struct{ ids []string }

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
	attempts *attempts
	clock    *clock.Fake
	logs     *bytes.Buffer
}

// newYear is already January in Istanbul.
var newYear = time.Date(2026, 12, 31, 23, 30, 0, 0, time.UTC)

func newWorld(t *testing.T, role domain.Role) *world {
	t.Helper()
	w := &world{actors: &actors{p: app.Profile{UserName: "Ayşe", OrganizationName: "Acme", Role: role}}, store: &store{},
		attempts: &attempts{}, clock: clock.NewFake(newYear), logs: &bytes.Buffer{}}
	svc, err := app.NewService(app.Deps{Store: w.store, Actors: w.actors, TitleKeys: titleKeys{}, Attempts: w.attempts,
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
