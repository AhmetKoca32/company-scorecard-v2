package app_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/AhmetKoca32/company-scorecard-v2/internal/quotes/app"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/quotes/domain"
)

func (w *world) customer(t *testing.T, title string, k int) app.CustomerResult {
	t.Helper()
	res, err := w.svc.AddCustomer(t.Context(), actor, app.AddCustomerInput{CustomerFields: app.CustomerFields{Title: title}, RequestKey: key(k)})
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func quoteOf(customerID string, k int) app.OpenQuoteInput {
	return app.OpenQuoteInput{RequestKey: key(k), QuoteFields: app.QuoteFields{CustomerID: customerID, Title: "Depo", Amount: 395_000 * domain.Lira, ValidUntil: "2027-01-31"}}
}

// Every command and query asks the matrix first: a refused role touches nothing.
func TestEveryUseCaseIsAuthorizedFirst(t *testing.T) {
	ctx := t.Context()
	calls := map[domain.Action]func(*world) error{
		domain.ReadCustomers: func(w *world) error { _, err := w.svc.Customers(ctx, actor); return err },
		domain.ReadQuotes:    func(w *world) error { _, err := w.svc.Quotes(ctx, actor); return err },
		// both with a key no one could have: the role is judged before the key
		domain.AddCustomer: func(w *world) error {
			_, err := w.svc.AddCustomer(ctx, actor, app.AddCustomerInput{RequestKey: "bad"})
			return err
		},
		domain.OpenQuote: func(w *world) error {
			_, err := w.svc.OpenQuote(ctx, actor, app.OpenQuoteInput{RequestKey: "bad"})
			return err
		},
		domain.ChangeQuote: func(w *world) error {
			_, err := w.svc.SendQuote(ctx, actor, app.ChangeInput{RequestKey: "bad"})
			return err
		},
	}
	for _, role := range []domain.Role{domain.RoleOwner, domain.RoleSales, domain.RoleFinance, domain.RoleViewer, "", "admin"} {
		for action, call := range calls {
			w := newWorld(t, role)
			err := call(w)
			if refused := errors.Is(err, app.ErrForbidden); refused == role.May(action) {
				t.Errorf("%q %s: %v", role, action, err)
			}
			if !role.May(action) && w.store.calls != 0 {
				t.Errorf("%q %s: a refused role must not reach the store", role, action)
			}
		}
	}
	w := newWorld(t, domain.RoleOwner)
	w.actors.err = app.ErrActorUnknown
	for action, call := range calls {
		if err := call(w); !errors.Is(err, app.ErrActorUnknown) {
			t.Errorf("%s: want ErrActorUnknown, got %v", action, err)
		}
	}
}

func TestAddCustomerOutcomes(t *testing.T) {
	w := newWorld(t, domain.RoleSales)
	first := w.customer(t, "Aras", 1)
	if first.Outcome != app.Created || first.Customer.ID == "" {
		t.Fatalf("%+v", first)
	}
	if again := w.customer(t, "Aras", 1); again.Outcome != app.Repeated || again.Customer.ID != first.Customer.ID {
		t.Errorf("the same request again gives its own customer, not a taken title: %+v", again)
	}
	if changed := w.customer(t, "Aras Kargo", 1); changed.Outcome != app.SavedEarlier || changed.Customer.Title != "Aras" {
		t.Errorf("a changed retry gives the stored customer and says so: %+v", changed)
	}
	if taken := w.customer(t, "ARAS", 2); taken.Outcome != app.TitleTaken || taken.Customer.ID != first.Customer.ID {
		t.Errorf("a new request with a taken title gives the existing customer: %+v", taken)
	}
	if len(w.store.customers) != 1 {
		t.Fatalf("one customer must exist, got %d", len(w.store.customers))
	}
}

// Two copies of one request race: the loser finds the title taken by its own twin and must still
// answer as a repeat.
func TestAddCustomerRaceIsARepeat(t *testing.T) {
	w := newWorld(t, domain.RoleOwner)
	w.store.race = func() { w.customer(t, "Aras", 1) }
	if res := w.customer(t, "Aras", 1); res.Outcome != app.Repeated || len(w.store.customers) != 1 {
		t.Fatalf("%+v with %d customers", res, len(w.store.customers))
	}
}

func TestOpenQuoteOutcomes(t *testing.T) {
	w, ctx := newWorld(t, domain.RoleSales), t.Context()
	c := w.customer(t, "Aras", 1).Customer.ID
	first, err := w.svc.OpenQuote(ctx, actor, quoteOf(c, 2))
	if err != nil || first.Outcome != app.Created || first.Quote.Number() != "TKF-2027-001" || first.Quote.ResponsibleID != actor.UserID {
		t.Fatalf("%+v, %v", first, err)
	}
	w.clock.Advance(90 * 24 * time.Hour) // the date sent is past by now
	if again, err := w.svc.OpenQuote(ctx, actor, quoteOf(c, 2)); err != nil || again.Outcome != app.Repeated || again.Quote.ID != first.Quote.ID {
		t.Errorf("a retry is recognized before its date is judged: %+v, %v", again, err)
	}
	in := quoteOf(c, 2)
	in.Amount = 5 * domain.Lira
	if changed, err := w.svc.OpenQuote(ctx, actor, in); err != nil || changed.Outcome != app.SavedEarlier || changed.Quote.Amount != 395_000*domain.Lira {
		t.Errorf("a changed retry gives the stored quote and says so: %+v, %v", changed, err)
	}
	if len(w.store.quotes) != 1 {
		t.Fatalf("one quote must exist, got %d", len(w.store.quotes))
	}
	for _, k := range []string{"", "x", strings.Repeat("a", 36)} {
		in := quoteOf(c, 3)
		in.RequestKey = k
		if _, err := w.svc.OpenQuote(ctx, actor, in); !errors.Is(err, app.ErrBadRequestKey) {
			t.Errorf("key %q: %v", k, err)
		}
	}
}

func TestOpenQuoteUnknownCustomer(t *testing.T) {
	w, ctx := newWorld(t, domain.RoleOwner), t.Context()
	missing := key(99)
	for _, id := range []string{missing, "not-an-id"} {
		if _, err := w.svc.OpenQuote(ctx, actor, quoteOf(id, 1)); !errors.Is(err, app.ErrCustomerNotFound) {
			t.Errorf("%s: %v", id, err)
		}
	}
	if len(w.attempts.ids) != 1 || w.attempts.ids[0] != "u1 "+missing {
		t.Errorf("a well-formed unknown id is reported once: %v", w.attempts.ids)
	}
	w.store.err = errors.New("boom")
	if _, err := w.svc.OpenQuote(ctx, actor, quoteOf(missing, 1)); errors.Is(err, app.ErrCustomerNotFound) || err == nil {
		t.Errorf("a store failure is not a missing customer: %v", err)
	}
}

func TestListFollowsTheRole(t *testing.T) {
	for role, want := range map[domain.Role]struct {
		asked            string
		ownOnly, mayOpen bool
	}{
		domain.RoleOwner: {"", false, true}, domain.RoleFinance: {"", false, false}, domain.RoleSales: {"u1", true, true},
	} {
		w := newWorld(t, role)
		l, err := w.svc.Quotes(t.Context(), actor)
		if err != nil || w.store.asked != want.asked || l.OwnOnly != want.ownOnly || l.MayOpen != want.mayOpen {
			t.Errorf("%s: filtered by %q, %+v, %v", role, w.store.asked, l, err)
		}
	}
}

func TestListDates(t *testing.T) {
	w, ctx := newWorld(t, domain.RoleOwner), t.Context()
	c := w.customer(t, "Aras", 1).Customer.ID
	if _, err := w.svc.OpenQuote(ctx, actor, quoteOf(c, 2)); err != nil {
		t.Fatal(err)
	}
	w.clock.Advance(22 * time.Hour) // 2 January, 00:30 in Istanbul
	l, err := w.svc.Quotes(ctx, actor)
	if err != nil {
		t.Fatal(err)
	}
	if got := l.Today.Format(domain.DateLayout) + " " + l.DefaultValidUntil.Format(domain.DateLayout) + " " + l.LastValidUntil.Format(domain.DateLayout); got != "2027-01-02 2027-02-01 2029-01-02" {
		t.Errorf("dates = %s", got)
	}
	if r := l.Rows[0]; r.AgeDays != 1 || r.DaysLeft != 29 {
		t.Errorf("age %d, left %d; want 1 and 29", r.AgeDays, r.DaysLeft)
	}
	w.actors.p.TimeZone = "Mars/Olympus"
	if _, err := w.svc.Quotes(ctx, actor); err != nil || !strings.Contains(w.logs.String(), "Mars/Olympus") {
		t.Errorf("an unusable zone falls back and is reported: %v, %s", err, w.logs)
	}
}
