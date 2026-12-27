// Package qhttp serves customers and quotes over HTTP.
package qhttp

import (
	"context"
	"errors"
	"log/slog"
	"math"
	"net/http"
	"time"

	"github.com/AhmetKoca32/company-scorecard-v2/internal/platform/problem"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/platform/server"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/quotes/app"
)

// timeout bounds one request, the session lookup of Auth included; the screen gives up after 10
// seconds, so the server answers before that.
const timeout = 5 * time.Second

// requestKeyHeader carries the client's idempotency key, a UUID.
const requestKeyHeader = "Idempotency-Key"

// Service is the part of app.Service the handlers call.
type Service interface {
	Customers(ctx context.Context, a app.Actor) ([]app.Customer, error)
	AddCustomer(ctx context.Context, a app.Actor, in app.AddCustomerInput) (app.CustomerResult, error)
	Quotes(ctx context.Context, a app.Actor) (app.List, error)
	OpenQuote(ctx context.Context, a app.Actor, in app.OpenQuoteInput) (app.QuoteResult, error)
	QuoteDetail(ctx context.Context, a app.Actor, id string) (app.Detail, error)
	SendQuote(ctx context.Context, a app.Actor, in app.ChangeInput) (app.ChangeResult, error)
	ReviseQuote(ctx context.Context, a app.Actor, in app.ChangeInput, f app.RevisionFields) (app.ChangeResult, error)
	CloseQuote(ctx context.Context, a app.Actor, in app.ChangeInput, f app.CloseFields) (app.ChangeResult, error)
	ClosedQuotes(ctx context.Context, a app.Actor, quarter string) (app.ClosedList, error)
}

// Limiter is the per-key request allowance (internal/platform/ratelimit satisfies it).
type Limiter interface {
	Allow(key string) (ok bool, retryAfter time.Duration)
}

// Options configure Handler. Auth and Actor belong to the identity module, which this package may
// not import (docs/architecture.md, rule 4); cmd/api passes them in.
type Options struct {
	Service Service
	// Auth lets a request through only with a valid session.
	Auth func(http.Handler) http.Handler
	// Actor reads the session Auth put in the context; false when there is none.
	Actor func(context.Context) (app.Actor, bool)
	// Writes is each user's allowance on the endpoints that add a record, and on the changes of quotes
	// together: a quote cannot be deleted, so a flood of them would spoil the organization's total for good.
	Writes Limiter
	// Details is each user's allowance on reading one quote: every miss writes an event.
	Details Limiter
	Log     *slog.Logger
}

// Handler serves the endpoints.
type Handler struct{ o Options }

// New returns a Handler. It refuses missing parts, so an unauthenticated or unlimited route cannot
// be wired.
func New(o Options) (*Handler, error) {
	if o.Service == nil || o.Auth == nil || o.Actor == nil || o.Writes == nil || o.Details == nil {
		return nil, errors.New("quotes: http handler needs Service, Auth, Actor, Writes and Details")
	}
	if o.Log == nil {
		o.Log = slog.Default()
	}
	return &Handler{o}, nil
}

// Routes registers the endpoints on mux.
func (h *Handler) Routes(mux *http.ServeMux) {
	mux.Handle("GET /api/v1/customers", h.guard(h.customers))
	mux.Handle("POST /api/v1/customers", h.guard(limited(h.o.Writes, "customers", h.addCustomer)))
	mux.Handle("GET /api/v1/quotes", h.guard(h.quotes))
	mux.Handle("POST /api/v1/quotes", h.guard(limited(h.o.Writes, "quotes", h.openQuote)))
	mux.Handle("GET /api/v1/quotes/closed", h.guard(h.closedQuotes))
	mux.Handle("GET /api/v1/quotes/{id}", h.guard(limited(h.o.Details, "detail", h.quoteDetail)))
	// one allowance for the three
	mux.Handle("POST /api/v1/quotes/{id}/send", h.guard(limited(h.o.Writes, "changes", h.sendQuote)))
	mux.Handle("POST /api/v1/quotes/{id}/revisions", h.guard(limited(h.o.Writes, "changes", h.reviseQuote)))
	mux.Handle("POST /api/v1/quotes/{id}/close", h.guard(limited(h.o.Writes, "changes", h.closeQuote)))
}

type handlerFunc func(http.ResponseWriter, *http.Request, app.Actor)

// guard gives the whole chain one deadline, lets only a session through and hands on who it is.
// Nothing else in the request can choose the organization.
func (h *Handler) guard(next handlerFunc) http.Handler {
	inner := h.o.Auth(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		a, ok := h.o.Actor(r.Context())
		if !ok {
			unauthorized(w)
			return
		}
		next(w, r, a)
	}))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), timeout)
		defer cancel()
		inner.ServeHTTP(w, r.WithContext(ctx))
	})
}

// limited answers a request past the user's allowance itself: the service, and so the event log, does not
// see it.
func limited(l Limiter, what string, next handlerFunc) handlerFunc {
	return func(w http.ResponseWriter, r *http.Request, a app.Actor) {
		if ok, wait := l.Allow(what + ":" + a.UserID); !ok {
			problem.Write(w, http.StatusTooManyRequests, "rate-limited", "Too many requests", "", max(int(math.Ceil(wait.Seconds())), 1))
			return
		}
		next(w, r, a)
	}
}

func (h *Handler) customers(w http.ResponseWriter, r *http.Request, a app.Actor) {
	cs, err := h.o.Service.Customers(r.Context(), a)
	if err != nil {
		h.fail(w, r, a, err)
		return
	}
	out := make([]customerJSON, len(cs))
	for i, c := range cs {
		out[i] = customerOf(c)
	}
	writeJSON(w, http.StatusOK, map[string]any{"customers": out})
}

func (h *Handler) addCustomer(w http.ResponseWriter, r *http.Request, a app.Actor) {
	var in struct {
		Title       string   `json:"title"`
		ContactName string   `json:"contact_name"`
		Email       string   `json:"email"`
		Phone       string   `json:"phone"`
		Tags        []string `json:"tags"`
	}
	if !decode(w, r, &in) {
		return
	}
	res, err := h.o.Service.AddCustomer(r.Context(), a, app.AddCustomerInput{RequestKey: r.Header.Get(requestKeyHeader),
		CustomerFields: app.CustomerFields{Title: in.Title, ContactName: in.ContactName, Email: in.Email, Phone: in.Phone, Tags: in.Tags}})
	if err != nil {
		h.fail(w, r, a, err)
		return
	}
	c := customerOf(res.Customer)
	switch res.Outcome {
	case app.Created:
		writeJSON(w, http.StatusCreated, c)
	case app.Repeated:
		writeJSON(w, http.StatusOK, c)
	case app.TitleTaken:
		writeProblem(w, http.StatusConflict, "title-taken", "Title taken", detailed{Customer: &c})
	default:
		writeProblem(w, http.StatusConflict, "already-saved", "Already saved", detailed{Customer: &c})
	}
}

func (h *Handler) quotes(w http.ResponseWriter, r *http.Request, a app.Actor) {
	l, err := h.o.Service.Quotes(r.Context(), a)
	if err != nil {
		h.fail(w, r, a, err)
		return
	}
	writeJSON(w, http.StatusOK, listOf(l))
}

func (h *Handler) openQuote(w http.ResponseWriter, r *http.Request, a app.Actor) {
	var in struct {
		CustomerID  string `json:"customer_id"`
		Title       string `json:"title"`
		AmountKurus int64  `json:"amount_kurus"`
		ValidUntil  string `json:"valid_until"`
	}
	if !decode(w, r, &in) {
		return
	}
	res, err := h.o.Service.OpenQuote(r.Context(), a, app.OpenQuoteInput{RequestKey: r.Header.Get(requestKeyHeader),
		QuoteFields: app.QuoteFields{CustomerID: in.CustomerID, Title: in.Title, Amount: app.Money(in.AmountKurus), ValidUntil: in.ValidUntil}})
	if err != nil {
		h.fail(w, r, a, err)
		return
	}
	q := quoteRefJSON{res.Quote.ID, res.Quote.Number()}
	switch res.Outcome {
	case app.Created:
		writeJSON(w, http.StatusCreated, q)
	case app.Repeated:
		writeJSON(w, http.StatusOK, q)
	default:
		writeProblem(w, http.StatusConflict, "already-saved", "Already saved", detailed{Quote: &q})
	}
}

// fail answers for every error of the service. What the client gets names no cause; the log line
// carries the ids the support code leads to, and no field a user typed.
func (h *Handler) fail(w http.ResponseWriter, r *http.Request, a app.Actor, err error) {
	var invalid app.ValidationError
	switch {
	case errors.As(err, &invalid):
		writeProblem(w, http.StatusUnprocessableEntity, "invalid-fields", "Invalid fields", detailed{Errors: fieldsOf(invalid)})
	case errors.Is(err, app.ErrBadRequestKey):
		problem.Write(w, http.StatusBadRequest, "invalid-input", "Invalid request", requestKeyHeader+" must be a UUID.", 0)
	case errors.Is(err, app.ErrActorUnknown):
		unauthorized(w)
	case errors.Is(err, app.ErrForbidden):
		problem.Write(w, http.StatusForbidden, "forbidden", "Forbidden", "", 0)
	case errors.Is(err, app.ErrBadQuarter):
		problem.Write(w, http.StatusBadRequest, "invalid-input", "Invalid request", "quarter must be written as 2026-Q4.", 0)
	case errors.Is(err, app.ErrQuoteChanged):
		problem.Write(w, http.StatusConflict, "quote-changed", "Quote changed", "", 0)
	case errors.Is(err, app.ErrInvalidTransition):
		problem.Write(w, http.StatusConflict, "transition-not-allowed", "Not allowed in this state", "", 0)
	case errors.Is(err, app.ErrCustomerNotFound), errors.Is(err, app.ErrQuoteNotFound):
		problem.Write(w, http.StatusNotFound, "not-found", "Not found", "", 0)
	default:
		ctx := r.Context()
		h.o.Log.ErrorContext(ctx, "quotes request failed", "request_id", server.RequestID(ctx), "tenant_id", a.OrganizationID, "route", r.Pattern, "err", err)
		problem.Write(w, http.StatusInternalServerError, "internal", "Internal error", "", 0)
	}
}

func unauthorized(w http.ResponseWriter) {
	w.Header().Set("WWW-Authenticate", `Bearer realm="api"`)
	problem.Write(w, http.StatusUnauthorized, "unauthorized", "Unauthorized", "Authentication is required.", 0)
}
