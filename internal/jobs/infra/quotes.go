package infra

import (
	"context"
	"errors"

	"github.com/AhmetKoca32/company-scorecard-v2/internal/jobs/app"
	quotes "github.com/AhmetKoca32/company-scorecard-v2/internal/quotes/app"
)

// Quotes implements app.Quotes with the quotes module.
type Quotes struct{ svc *quotes.Service }

// NewQuotes binds the port.
func NewQuotes(s *quotes.Service) Quotes { return Quotes{svc: s} }

func actorOf(a app.Actor) quotes.Actor {
	return quotes.Actor{UserID: a.UserID, OrganizationID: a.OrganizationID}
}

// refusals are the quotes module's errors and what this module calls them.
var refusals = []struct{ theirs, ours error }{
	{quotes.ErrActorUnknown, app.ErrActorUnknown},
	{quotes.ErrForbidden, app.ErrForbidden},
	{quotes.ErrBadRequestKey, app.ErrBadRequestKey},
	{quotes.ErrQuoteNotFound, app.ErrQuoteNotFound},
	{quotes.ErrCustomerNotFound, app.ErrCustomerNotFound},
	{quotes.ErrQuoteChanged, app.ErrQuoteChanged},
	{quotes.ErrInvalidTransition, app.ErrNotAllowed},
}

// translated turns a refusal into this module's; any other error passes as it is, and so do the ones of
// this module's own checks, which come back through UndoWin.
func translated(err error) error {
	var invalid quotes.ValidationError
	if errors.As(err, &invalid) {
		out := make(app.ValidationError, len(invalid))
		for i, f := range invalid {
			out[i] = app.FieldError{Field: f.Field, Code: f.Code}
		}
		return out
	}
	for _, r := range refusals {
		if errors.Is(err, r.theirs) {
			return r.ours
		}
	}
	return err
}

func quoteOf(q quotes.QuoteForJob) app.Quote {
	return app.Quote{ID: q.ID, Number: q.Number(), CustomerID: q.CustomerID, Title: q.Title, ResponsibleID: q.ResponsibleID,
		Rev: q.Rev, Amount: app.Money(q.Amount), Version: q.Version, Won: q.Won}
}

func changeInput(in app.SeenQuote) quotes.ChangeInput {
	return quotes.ChangeInput{QuoteID: in.QuoteID, Version: in.Version, RequestKey: in.RequestKey}
}

// See asks whether the actor sees the quote.
func (x Quotes) See(ctx context.Context, a app.Actor, quoteID string) error {
	return translated(x.svc.SeeQuote(ctx, actorOf(a), quoteID))
}

// SeeCustomer asks whether the organization has the customer.
func (x Quotes) SeeCustomer(ctx context.Context, a app.Actor, customerID string) error {
	return translated(x.svc.SeeCustomer(ctx, actorOf(a), customerID))
}

// Lock reads the quote and holds it.
func (x Quotes) Lock(ctx context.Context, a app.Actor, quoteID string) (app.Quote, error) {
	q, err := x.svc.LockQuote(ctx, actorOf(a), quoteID)
	if err != nil {
		return app.Quote{}, translated(err)
	}
	return quoteOf(q), nil
}

// Win concludes the quote as won.
func (x Quotes) Win(ctx context.Context, a app.Actor, in app.SeenQuote, reason, note string) (app.Quote, bool, error) {
	q, err := x.svc.WinQuote(ctx, actorOf(a), changeInput(in), reason, note)
	if err != nil {
		return app.Quote{}, false, translated(err)
	}
	return quoteOf(q), q.Repeated, nil
}

// UndoWin takes the win back.
func (x Quotes) UndoWin(ctx context.Context, a app.Actor, in app.SeenQuote, reason string, seen, state func(context.Context) error) (app.Quote, bool, error) {
	q, err := x.svc.UndoWin(ctx, actorOf(a), changeInput(in), reason, seen, state)
	if err != nil {
		return app.Quote{}, false, translated(err)
	}
	return quoteOf(q), q.Repeated, nil
}

// CustomerTitles reads the customers' titles.
func (x Quotes) CustomerTitles(ctx context.Context, a app.Actor, ids []string) (map[string]string, error) {
	m, err := x.svc.CustomerTitles(ctx, actorOf(a), ids)
	return m, translated(err)
}

// Numbers reads the quotes' visible ids.
func (x Quotes) Numbers(ctx context.Context, a app.Actor, quoteIDs []string) (map[string]string, error) {
	m, err := x.svc.QuoteNumbers(ctx, actorOf(a), quoteIDs)
	return m, translated(err)
}

// Title applies the rules of a quote's title.
func (Quotes) Title(s string) (title, code string) { return quotes.TitleOf(s) }

// Reason applies the rules of an undone win's reason.
func (Quotes) Reason(s string) (reason, code string) { return quotes.ReasonOf(s) }
