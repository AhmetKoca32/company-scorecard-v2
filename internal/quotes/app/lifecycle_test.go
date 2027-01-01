package app_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/AhmetKoca32/company-scorecard-v2/internal/quotes/app"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/quotes/domain"
)

// opened gives a world with one draft of the actor and its id.
func opened(t *testing.T, role domain.Role) (*world, string) {
	t.Helper()
	w := newWorld(t, domain.RoleOwner)
	res, err := w.svc.OpenQuote(t.Context(), actor, quoteOf(w.customer(t, "Aras", 1).Customer.ID, 2))
	if err != nil {
		t.Fatal(err)
	}
	w.actors.p.Role = role
	return w, res.Quote.ID
}

func in(id string, version, k int) app.ChangeInput {
	return app.ChangeInput{QuoteID: id, Version: version, RequestKey: key(k)}
}

var (
	revised = app.RevisionFields{Amount: 350_000 * domain.Lira, ValidUntil: "2027-02-10", Note: "indirim"}
	lost    = app.CloseFields{Outcome: domain.StatusLost, Reason: domain.ReasonPrice}
)

// The rest of the use cases that name a quote or read the concluded ones, role by role.
func TestLifecycleUseCasesAreAuthorizedFirst(t *testing.T) {
	ctx := t.Context()
	for _, c := range []struct {
		name   string
		action domain.Action
		call   func(*world) error
	}{
		{"detail", domain.ReadQuotes, func(w *world) error { _, err := w.svc.QuoteDetail(ctx, actor, "bad"); return err }},
		{"closed", domain.ReadQuotes, func(w *world) error { _, err := w.svc.ClosedQuotes(ctx, actor, "bad"); return err }},
		{"send", domain.ChangeQuote, func(w *world) error { _, err := w.svc.SendQuote(ctx, actor, app.ChangeInput{}); return err }},
		{"revise", domain.ChangeQuote, func(w *world) error {
			_, err := w.svc.ReviseQuote(ctx, actor, app.ChangeInput{}, app.RevisionFields{})
			return err
		}},
		{"close", domain.ChangeQuote, func(w *world) error {
			_, err := w.svc.CloseQuote(ctx, actor, app.ChangeInput{}, app.CloseFields{})
			return err
		}},
	} {
		for _, role := range []domain.Role{domain.RoleOwner, domain.RoleSales, domain.RoleFinance, domain.RoleViewer, "", "admin"} {
			w := newWorld(t, role)
			if err := c.call(w); err == nil || errors.Is(err, app.ErrForbidden) == role.May(c.action) {
				t.Errorf("%q %s: %v", role, c.name, err)
			}
			if w.store.calls != 0 {
				t.Errorf("%q %s reached the store", role, c.name)
			}
		}
	}
}

func TestChangesFollowTheTable(t *testing.T) {
	w, id := opened(t, domain.RoleSales)
	ctx := t.Context()
	res, err := w.svc.SendQuote(ctx, actor, in(id, 0, 10))
	if err != nil || res.Change.Operation != domain.OpSend || res.Detail.Status != domain.StatusSent || res.Detail.Version != 1 {
		t.Fatalf("%+v, %v", res, err)
	}
	if _, err := w.svc.SendQuote(ctx, actor, in(id, 1, 11)); !errors.Is(err, app.ErrInvalidTransition) {
		t.Errorf("a sent quote is not sent again: %v", err)
	}
	res, err = w.svc.ReviseQuote(ctx, actor, in(id, 1, 12), revised)
	if err != nil || res.Change.Rev != 1 || res.Detail.Rev != 1 || res.Detail.Amount != revised.Amount || res.Detail.Status != domain.StatusRevising {
		t.Fatalf("%+v, %v", res, err)
	}
	if got := res.Detail.Outcomes; !slices.Equal(got, []app.QuoteStatus{domain.StatusLost, domain.StatusAbandoned}) || !res.Detail.MaySend || !res.Detail.MayRevise {
		t.Errorf("what may follow: %+v", res.Detail)
	}
	if _, err := w.svc.CloseQuote(ctx, actor, in(id, 2, 13), app.CloseFields{Outcome: domain.StatusWon}); !errors.Is(err, app.ErrInvalidTransition) {
		t.Errorf("a quote being revised is not won: %v", err)
	}
	res, err = w.svc.CloseQuote(ctx, actor, in(id, 2, 14), lost)
	if err != nil || res.Detail.Closing == nil || res.Detail.Closing.Reason != domain.ReasonPrice || res.Detail.Closing.By != "Ad u1" || len(res.Detail.Outcomes) != 0 || res.Detail.MaySend || res.Detail.MayRevise {
		t.Fatalf("%+v, %v", res, err)
	}
	// nothing follows a conclusion, whatever is wrong with the fields too
	for name, call := range map[string]func() error{
		"send":   func() error { _, err := w.svc.SendQuote(ctx, actor, in(id, 3, 20)); return err },
		"revise": func() error { _, err := w.svc.ReviseQuote(ctx, actor, in(id, 3, 21), app.RevisionFields{}); return err },
		"close":  func() error { _, err := w.svc.CloseQuote(ctx, actor, in(id, 3, 22), lost); return err },
		"unknown": func() error {
			_, err := w.svc.CloseQuote(ctx, actor, in(id, 3, 23), app.CloseFields{Outcome: "x"})
			return err
		},
	} {
		if err := call(); !errors.Is(err, app.ErrInvalidTransition) {
			t.Errorf("%s after the end: %v", name, err)
		}
	}
	if len(w.store.changes) != 3 {
		t.Errorf("three changes, got %d", len(w.store.changes))
	}
}

func TestRefusedFieldsStoreNothing(t *testing.T) {
	w, id := opened(t, domain.RoleOwner)
	ctx := t.Context()
	var invalid app.ValidationError
	if _, err := w.svc.ReviseQuote(ctx, actor, in(id, 0, 10), app.RevisionFields{}); !errors.As(err, &invalid) || len(invalid) != 3 {
		t.Errorf("%v", err)
	}
	for _, f := range []app.CloseFields{{}, {Outcome: "x"}, {Outcome: "send"}, {Outcome: domain.StatusAbandoned, Reason: domain.ReasonPrice}} {
		if _, err := w.svc.CloseQuote(ctx, actor, in(id, 0, 11), f); !errors.As(err, &invalid) {
			t.Errorf("%+v: %v", f, err)
		}
	}
	if len(w.store.changes) != 0 {
		t.Errorf("%d changes stored", len(w.store.changes))
	}
}

func TestStaleVersionIsRefused(t *testing.T) {
	w, id := opened(t, domain.RoleOwner)
	ctx := t.Context()
	// a revision of a draft changes the amount but not the state: the version still tells
	if _, err := w.svc.ReviseQuote(ctx, actor, in(id, 0, 10), revised); err != nil {
		t.Fatal(err)
	}
	if _, err := w.svc.SendQuote(ctx, actor, in(id, 0, 11)); !errors.Is(err, app.ErrQuoteChanged) {
		t.Errorf("old version: %v", err)
	}
	if _, err := w.svc.SendQuote(ctx, actor, in(id, 5, 12)); !errors.Is(err, app.ErrQuoteChanged) {
		t.Errorf("a version that never was: %v", err)
	}
	// another change wins between the check and the write
	w.store.race = func() { _, _ = w.svc.ReviseQuote(ctx, actor, in(id, 1, 13), revised) }
	if _, err := w.svc.SendQuote(ctx, actor, in(id, 1, 14)); !errors.Is(err, app.ErrQuoteChanged) {
		t.Errorf("lost race: %v", err)
	}
	if n := len(w.store.changes); n != 2 {
		t.Errorf("%d changes", n)
	}
}

func TestRepeatedChangeAnswersAsTheFirst(t *testing.T) {
	w, id := opened(t, domain.RoleOwner)
	ctx := t.Context()
	first := func() (app.ChangeResult, error) { return w.svc.ReviseQuote(ctx, actor, in(id, 0, 10), revised) }
	w.store.race = func() { _, _ = first() } // the same request twice at once
	if res, err := first(); err != nil || res.Change.Rev != 1 || len(w.store.changes) != 1 {
		t.Fatalf("%+v, %v, %d changes", res, err, len(w.store.changes))
	}
	if _, err := w.svc.ReviseQuote(ctx, actor, in(id, 1, 11), revised); err != nil {
		t.Fatal(err)
	}
	w.clock.Advance(90 * 24 * time.Hour) // the date sent is past by now
	if res, err := first(); err != nil || res.Change.Rev != 1 || res.Detail.Rev != 2 {
		t.Errorf("a repeat names its own revision and shows the present quote: %+v, %v", res, err)
	}
	other := revised
	other.Note = "başka"
	if _, err := w.svc.ReviseQuote(ctx, actor, in(id, 0, 10), other); !errors.Is(err, app.ErrQuoteChanged) {
		t.Errorf("same key, other content: %v", err)
	}
	if _, err := w.svc.ReviseQuote(ctx, actor, in(id, 1, 10), revised); !errors.Is(err, app.ErrQuoteChanged) {
		t.Errorf("same key, other version: %v", err)
	}
	if _, err := w.svc.SendQuote(ctx, actor, in(id, 0, 10)); !errors.Is(err, app.ErrQuoteChanged) {
		t.Errorf("same key, other operation: %v", err)
	}
	if len(w.store.changes) != 2 {
		t.Errorf("%d changes", len(w.store.changes))
	}
}

func TestUnseenQuoteIsMissing(t *testing.T) {
	w, id := opened(t, domain.RoleSales)
	ctx := t.Context()
	colleague := app.Actor{UserID: "u2", OrganizationID: "o1"}
	for _, q := range []string{id, key(99)} {
		if _, err := w.svc.QuoteDetail(ctx, colleague, q); !errors.Is(err, app.ErrQuoteNotFound) {
			t.Errorf("detail of %s: %v", q, err)
		}
		if _, err := w.svc.SendQuote(ctx, colleague, in(q, 0, 10)); !errors.Is(err, app.ErrQuoteNotFound) {
			t.Errorf("sending %s: %v", q, err)
		}
	}
	if want := []string{"u2 " + id, "u2 " + id, "u2 " + key(99), "u2 " + key(99)}; !slices.Equal(w.attempts.quotes, want) {
		t.Errorf("events: %v", w.attempts.quotes)
	}
	if _, err := w.svc.QuoteDetail(ctx, colleague, "not-an-id"); !errors.Is(err, app.ErrQuoteNotFound) || len(w.attempts.quotes) != 4 {
		t.Errorf("a malformed id is missing too, without an event: %v", err)
	}
	w.store.err = errors.New("boom")
	if _, err := w.svc.QuoteDetail(ctx, actor, id); err == nil || errors.Is(err, app.ErrQuoteNotFound) {
		t.Errorf("a store failure is not a missing quote: %v", err)
	}
}

func TestDetailOffersActionsByRole(t *testing.T) {
	for role, may := range map[domain.Role]bool{domain.RoleOwner: true, domain.RoleSales: true, domain.RoleFinance: false} {
		w, id := opened(t, role)
		d, err := w.svc.QuoteDetail(t.Context(), actor, id)
		if err != nil || d.MaySend != may || d.MayRevise != may || (len(d.Outcomes) == 1) != may || d.Outcomes == nil {
			t.Errorf("%s: %+v, %v", role, d, err)
		}
		if d.DayEndsIn != 21*time.Hour+30*time.Minute {
			t.Errorf("Istanbul's day ends in %s", d.DayEndsIn)
		}
	}
}

func TestClosedQuotesOfAQuarter(t *testing.T) {
	w, id := opened(t, domain.RoleSales)
	ctx := t.Context()
	l, err := w.svc.Quotes(ctx, actor)
	if err != nil || l.HasClosed || len(l.Rows) != 1 {
		t.Fatalf("%+v, %v", l, err)
	}
	if _, err := w.svc.SendQuote(ctx, actor, in(id, 0, 10)); err != nil {
		t.Fatal(err)
	}
	if _, err := w.svc.CloseQuote(ctx, actor, in(id, 1, 11), lost); err != nil {
		t.Fatal(err)
	}
	w.clock.Advance(100 * 24 * time.Hour) // April
	c, err := w.svc.ClosedQuotes(ctx, actor, "")
	if err != nil || c.Quarter.String() != "2027-Q2" || len(c.Quarters) != 2 || len(c.Rows) != 0 || c.Rate != nil || !c.OwnOnly {
		t.Fatalf("%+v, %v", c, err)
	}
	c, err = w.svc.ClosedQuotes(ctx, actor, "2027-Q1")
	if err != nil || len(c.Rows) != 1 || c.Rate == nil || *c.Rate != (app.WinRate{}) || c.Record.Lost.Count != 1 {
		t.Fatalf("%+v, %v", c, err)
	}
	if l, err := w.svc.Quotes(ctx, actor); err != nil || !l.HasClosed || len(l.Rows) != 0 {
		t.Errorf("%+v, %v", l, err)
	}
	if _, err := w.svc.ClosedQuotes(ctx, actor, "2026-Q5"); !errors.Is(err, app.ErrBadQuarter) {
		t.Errorf("%v", err)
	}
	w.actors.p.Role = domain.RoleFinance
	if c, err := w.svc.ClosedQuotes(ctx, actor, ""); err != nil || c.OwnOnly || w.store.asked != "" {
		t.Errorf("finance sees all: %+v, %v", c, err)
	}
}

// 0010/AC-2: a win needs a plan, which this command does not take. Everything else is judged before.
func TestClosingAsWonIsRefused(t *testing.T) {
	w, id := opened(t, domain.RoleOwner)
	ctx := t.Context()
	won := app.CloseFields{Outcome: domain.StatusWon}
	if _, err := w.svc.CloseQuote(ctx, actor, in(id, 0, 10), won); !errors.Is(err, app.ErrInvalidTransition) {
		t.Errorf("a draft is not won, plan or not: %v", err)
	}
	if _, err := w.svc.SendQuote(ctx, actor, in(id, 0, 11)); err != nil {
		t.Fatal(err)
	}
	var invalid app.ValidationError
	if _, err := w.svc.CloseQuote(ctx, actor, in(id, 1, 12), won); !errors.As(err, &invalid) || invalid.Error() != "invalid input: plan: required" {
		t.Errorf("%v", err)
	}
	won.Reason = domain.ReasonPrice
	if _, err := w.svc.CloseQuote(ctx, actor, in(id, 1, 13), won); !errors.As(err, &invalid) || invalid.Error() != "invalid input: reason: invalid" {
		t.Errorf("%v", err)
	}
	if len(w.store.changes) != 1 {
		t.Errorf("%d changes", len(w.store.changes))
	}
}

// 0010/AC-14: what the jobs module calls, with its own checks in their place.
func TestWinAndUndo(t *testing.T) {
	w, id := opened(t, domain.RoleOwner)
	ctx := t.Context()
	if _, err := w.svc.SendQuote(ctx, actor, in(id, 0, 10)); err != nil {
		t.Fatal(err)
	}
	got, err := w.svc.WinQuote(ctx, actor, in(id, 1, 11), "", " imzalandı ")
	if err != nil || !got.Won || got.Repeated || got.Number() != "TKF-2027-001" || w.store.changes[1].Note != "imzalandı" {
		t.Fatalf("%+v, %v", got, err)
	}
	if again, err := w.svc.WinQuote(ctx, actor, in(id, 1, 11), "", "imzalandı"); err != nil || !again.Repeated {
		t.Errorf("the same request again: %+v, %v", again, err)
	}
	d, err := w.svc.QuoteDetail(ctx, actor, id)
	if err != nil || !d.MayOpenJob || !d.MayUndoWin || d.Job != nil || d.Undone != nil || d.Closing == nil {
		t.Errorf("won, without a job: %+v, %v", d, err)
	}
	w.jobs.active[id] = app.JobRef{ID: "j1", Number: "İŞ-001", Version: 2}
	if d, err := w.svc.QuoteDetail(ctx, actor, id); err != nil || d.MayOpenJob || !d.MayUndoWin || d.Job == nil || d.Job.Version != 2 {
		t.Errorf("won, with a job: %+v, %v", d, err)
	}

	order, stop := []string{}, ""
	check := func(name string) func(context.Context) error {
		return func(context.Context) error {
			order = append(order, name)
			if stop == name {
				return errors.New(name)
			}
			return nil
		}
	}
	undo := func(version, k int, reason string) (app.QuoteForJob, error) {
		order = order[:0]
		return w.svc.UndoWin(ctx, actor, in(id, version, k), reason, check("seen"), check("state"))
	}
	if _, err := undo(1, 12, ""); !errors.Is(err, app.ErrQuoteChanged) || len(order) != 0 {
		t.Errorf("an old version comes before the caller's checks: %v %v", err, order)
	}
	for _, name := range []string{"seen", "state"} {
		stop = name
		if _, err := undo(2, 12, ""); err == nil || err.Error() != name {
			t.Errorf("%s comes before the reason: %v", name, err)
		}
	}
	stop = ""
	var invalid app.ValidationError
	if _, err := undo(2, 12, " "); !errors.As(err, &invalid) || invalid.Error() != "invalid input: reason: required" {
		t.Errorf("%v", err)
	}
	w.clock.Advance(24 * time.Hour)
	if got, err := undo(2, 12, "yanlış"); err != nil || got.Repeated || !slices.Equal(order, []string{"seen", "state"}) {
		t.Fatalf("%+v, %v %v", got, err, order)
	}
	if got, err := undo(2, 12, "yanlış"); err != nil || !got.Repeated || len(order) != 0 {
		t.Errorf("a repeated undoing asks nothing: %+v, %v %v", got, err, order)
	}
	d, err = w.svc.QuoteDetail(ctx, actor, id)
	if err != nil || d.Status != domain.StatusSent || d.Closing != nil || d.Undone == nil || d.Undone.Note != "yanlış" || d.Undone.By != "Ad u1" || d.MayUndoWin || d.MayOpenJob || d.Job != nil || len(d.Outcomes) != 3 {
		t.Errorf("undone: %+v, %v", d, err)
	}
	if _, err := undo(3, 13, "x"); !errors.Is(err, app.ErrInvalidTransition) {
		t.Errorf("a sent quote: %v", err)
	}
	if l, err := w.svc.Quotes(ctx, actor); err != nil || l.HasClosed || len(l.Rows) != 1 {
		t.Errorf("back in the pipeline: %+v, %v", l, err)
	}
	if _, err := w.svc.WinQuote(ctx, actor, in(id, 3, 14), "", ""); err != nil {
		t.Fatal(err)
	}
	if d, err := w.svc.QuoteDetail(ctx, actor, id); err != nil || d.Undone != nil || d.Closing == nil {
		t.Errorf("won again: %+v, %v", d, err)
	}
	for _, role := range []domain.Role{domain.RoleSales, domain.RoleFinance, domain.RoleViewer} {
		w.actors.p.Role = role
		if _, err := undo(4, 15, "x"); !errors.Is(err, app.ErrForbidden) {
			t.Errorf("%s: %v", role, err)
		}
	}
	w.actors.p.Role = domain.RoleSales
	if d, err := w.svc.QuoteDetail(ctx, actor, id); err != nil || d.MayUndoWin {
		t.Errorf("sales is offered the undoing: %v", err)
	}
}

func TestSeeCustomer(t *testing.T) {
	w := newWorld(t, domain.RoleOwner)
	known := w.customer(t, "Aras", 1).Customer.ID
	if err := w.svc.SeeCustomer(t.Context(), actor, known); err != nil {
		t.Error(err)
	}
	for _, id := range []string{key(9), "bad", ""} {
		if err := w.svc.SeeCustomer(t.Context(), actor, id); !errors.Is(err, app.ErrCustomerNotFound) {
			t.Errorf("%q: %v", id, err)
		}
	}
	if !slices.Equal(w.attempts.ids, []string{"u1 " + key(9)}) {
		t.Errorf("%v", w.attempts.ids)
	}
}
