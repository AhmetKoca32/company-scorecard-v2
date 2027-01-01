// Package jhttp serves jobs over HTTP, and the three commands on a quote that change its job with it.
package jhttp

import (
	"context"
	"errors"
	"log/slog"
	"math"
	"net/http"
	"time"

	"github.com/AhmetKoca32/company-scorecard-v2/internal/jobs/app"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/platform/problem"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/platform/server"
)

// timeout bounds one request, the session lookup of Auth included; the screen gives up after 10
// seconds, so the server answers before that.
const timeout = 5 * time.Second

// requestKeyHeader carries the client's idempotency key, a UUID.
const requestKeyHeader = "Idempotency-Key"

// Service is the part of app.Service the handlers call.
type Service interface {
	Jobs(ctx context.Context, a app.Actor, view app.JobStatus) (app.List, error)
	JobDetail(ctx context.Context, a app.Actor, id string) (app.Detail, error)
	OpenDirect(ctx context.Context, a app.Actor, in app.DirectInput) (app.Opened, error)
	ChangePlan(ctx context.Context, a app.Actor, in app.ChangeInput, f app.PlanFields) (app.Ref, error)
	CancelJob(ctx context.Context, a app.Actor, in app.ChangeInput, reason string) (app.Ref, error)
	WinQuote(ctx context.Context, a app.Actor, in app.SeenQuote, reason, note string, f app.PlanFields) (app.Opened, error)
	OpenForQuote(ctx context.Context, a app.Actor, in app.SeenQuote, f app.PlanFields) (app.Opened, error)
	UndoWin(ctx context.Context, a app.Actor, in app.SeenQuote, seen *app.SeenJob, reason string) (app.Undone, error)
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
	// Writes is each user's allowance on the commands together: a job cannot be deleted.
	Writes Limiter
	// Details is each user's allowance on reading one job: every miss writes an event.
	Details Limiter
	Log     *slog.Logger
}

// Handler serves the endpoints.
type Handler struct{ o Options }

// New returns a Handler. It refuses missing parts, so an unauthenticated or unlimited route cannot
// be wired.
func New(o Options) (*Handler, error) {
	if o.Service == nil || o.Auth == nil || o.Actor == nil || o.Writes == nil || o.Details == nil {
		return nil, errors.New("jobs: http handler needs Service, Auth, Actor, Writes and Details")
	}
	if o.Log == nil {
		o.Log = slog.Default()
	}
	return &Handler{o}, nil
}

// Routes registers the endpoints on mux.
func (h *Handler) Routes(mux *http.ServeMux) {
	mux.Handle("GET /api/v1/jobs", h.guard(h.jobs))
	mux.Handle("GET /api/v1/jobs/{id}", h.guard(limited(h.o.Details, "job", h.jobDetail)))
	for pattern, next := range map[string]handlerFunc{
		"POST /api/v1/jobs":                 h.openDirect,
		"POST /api/v1/jobs/{id}/plan":       h.changePlan,
		"POST /api/v1/jobs/{id}/cancel":     h.cancelJob,
		"POST /api/v1/quotes/{id}/win":      h.winQuote,
		"POST /api/v1/quotes/{id}/job":      h.openForQuote,
		"POST /api/v1/quotes/{id}/undo-win": h.undoWin,
	} {
		mux.Handle(pattern, h.guard(limited(h.o.Writes, "jobs", next)))
	}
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

func (h *Handler) jobs(w http.ResponseWriter, r *http.Request, a app.Actor) {
	view := r.URL.Query().Get("view")
	if view == "" {
		view = "active"
	}
	l, err := h.o.Service.Jobs(r.Context(), a, app.JobStatus(view))
	if err != nil {
		h.fail(w, r, a, err)
		return
	}
	writeJSON(w, http.StatusOK, listOf(l))
}

func (h *Handler) jobDetail(w http.ResponseWriter, r *http.Request, a app.Actor) {
	d, err := h.o.Service.JobDetail(r.Context(), a, r.PathValue("id"))
	if err != nil {
		h.fail(w, r, a, err)
		return
	}
	writeJSON(w, http.StatusOK, detailOf(d))
}

func (h *Handler) openDirect(w http.ResponseWriter, r *http.Request, a app.Actor) {
	var in struct {
		CustomerID         string   `json:"customer_id"`
		Title              string   `json:"title"`
		AmountKurus        int64    `json:"amount_kurus"`
		MonthlyAmountKurus int64    `json:"monthly_amount_kurus"`
		Plan               planJSON `json:"plan"`
	}
	if !decode(w, r, &in) {
		return
	}
	o, err := h.o.Service.OpenDirect(r.Context(), a, app.DirectInput{CustomerID: in.CustomerID, Title: in.Title, Amount: app.Money(in.AmountKurus),
		Monthly: app.Money(in.MonthlyAmountKurus), Plan: in.Plan.fields(), RequestKey: r.Header.Get(requestKeyHeader)})
	if err == nil && !o.Repeated {
		writeJSON(w, http.StatusCreated, doneJSON{refOf(&o.Job), nil})
		return
	}
	if errors.Is(err, app.ErrSavedEarlier) { // the screen names the job the first attempt opened
		writeSaved(w, o.Job)
		return
	}
	h.done(w, r, a, &o.Job, nil, err)
}

// seen is the version of the quote or the job the user's screen showed. Without it a request is refused:
// taking 0 for a missing one would change something nobody looked at.
type seen struct {
	Version *int `json:"version"`
}

func (s seen) ok(w http.ResponseWriter) bool {
	if s.Version == nil {
		badRequest(w, "version is required.")
	}
	return s.Version != nil
}

func (s seen) job(r *http.Request) app.ChangeInput {
	return app.ChangeInput{JobID: r.PathValue("id"), Version: *s.Version, RequestKey: r.Header.Get(requestKeyHeader)}
}

func (s seen) quote(r *http.Request) app.SeenQuote {
	return app.SeenQuote{QuoteID: r.PathValue("id"), Version: *s.Version, RequestKey: r.Header.Get(requestKeyHeader)}
}

func (h *Handler) changePlan(w http.ResponseWriter, r *http.Request, a app.Actor) {
	var in struct {
		seen
		Plan planJSON `json:"plan"`
	}
	if !decode(w, r, &in) || !in.ok(w) {
		return
	}
	j, err := h.o.Service.ChangePlan(r.Context(), a, in.job(r), in.Plan.fields())
	h.done(w, r, a, &j, nil, err)
}

func (h *Handler) cancelJob(w http.ResponseWriter, r *http.Request, a app.Actor) {
	var in struct {
		seen
		Reason string `json:"reason"`
	}
	if !decode(w, r, &in) || !in.ok(w) {
		return
	}
	j, err := h.o.Service.CancelJob(r.Context(), a, in.job(r), in.Reason)
	h.done(w, r, a, &j, nil, err)
}

func (h *Handler) winQuote(w http.ResponseWriter, r *http.Request, a app.Actor) {
	var in struct {
		seen
		Reason string   `json:"reason"` // no win has one; it is read to be refused
		Note   string   `json:"note"`
		Plan   planJSON `json:"plan"`
	}
	if !decode(w, r, &in) || !in.ok(w) {
		return
	}
	o, err := h.o.Service.WinQuote(r.Context(), a, in.quote(r), in.Reason, in.Note, in.Plan.fields())
	h.done(w, r, a, &o.Job, o.Quote, err)
}

func (h *Handler) openForQuote(w http.ResponseWriter, r *http.Request, a app.Actor) {
	var in struct {
		seen
		Plan planJSON `json:"plan"`
	}
	if !decode(w, r, &in) || !in.ok(w) {
		return
	}
	o, err := h.o.Service.OpenForQuote(r.Context(), a, in.quote(r), in.Plan.fields())
	h.done(w, r, a, &o.Job, o.Quote, err)
}

func (h *Handler) undoWin(w http.ResponseWriter, r *http.Request, a app.Actor) {
	var in struct {
		seen
		Job    seenJobJSON `json:"job"`
		Reason string      `json:"reason"`
	}
	if !decode(w, r, &in) || !in.ok(w) {
		return
	}
	if !in.Job.given {
		badRequest(w, "job is required: null, or its id and version.")
		return
	}
	u, err := h.o.Service.UndoWin(r.Context(), a, in.quote(r), in.Job.job, in.Reason)
	h.done(w, r, a, u.Job, &u.Quote, err)
}

func (h *Handler) done(w http.ResponseWriter, r *http.Request, a app.Actor, job, quote *app.Ref, err error) {
	if err != nil {
		h.fail(w, r, a, err)
		return
	}
	writeJSON(w, http.StatusOK, doneJSON{refOf(job), refOf(quote)})
}

// fail answers for every error of the service. What the client gets names no cause; the log line
// carries the ids the support code leads to, and no field a user typed.
func (h *Handler) fail(w http.ResponseWriter, r *http.Request, a app.Actor, err error) {
	var invalid app.ValidationError
	switch {
	case errors.As(err, &invalid):
		writeInvalid(w, invalid)
	case errors.Is(err, app.ErrBadRequestKey):
		badRequest(w, requestKeyHeader+" must be a UUID.")
	case errors.Is(err, app.ErrBadView):
		badRequest(w, "view must be active or cancelled.")
	case errors.Is(err, app.ErrActorUnknown):
		unauthorized(w)
	case errors.Is(err, app.ErrForbidden):
		problem.Write(w, http.StatusForbidden, "forbidden", "Forbidden", "", 0)
	case errors.Is(err, app.ErrJobNotFound), errors.Is(err, app.ErrQuoteNotFound), errors.Is(err, app.ErrCustomerNotFound):
		problem.Write(w, http.StatusNotFound, "not-found", "Not found", "", 0)
	case errors.Is(err, app.ErrJobChanged):
		problem.Write(w, http.StatusConflict, "job-changed", "Job changed", "", 0)
	case errors.Is(err, app.ErrQuoteChanged):
		problem.Write(w, http.StatusConflict, "quote-changed", "Quote changed", "", 0)
	case errors.Is(err, app.ErrSavedEarlier):
		problem.Write(w, http.StatusConflict, "already-saved", "Already saved", "", 0)
	case errors.Is(err, app.ErrNotAllowed):
		problem.Write(w, http.StatusConflict, "transition-not-allowed", "Not allowed in this state", "", 0)
	case errors.Is(err, app.ErrCollected):
		problem.Write(w, http.StatusConflict, "has-collections", "Job has collections", "", 0)
	default:
		ctx := r.Context()
		h.o.Log.ErrorContext(ctx, "jobs request failed", "request_id", server.RequestID(ctx), "tenant_id", a.OrganizationID, "route", r.Pattern, "err", err)
		problem.Write(w, http.StatusInternalServerError, "internal", "Internal error", "", 0)
	}
}

func unauthorized(w http.ResponseWriter) {
	w.Header().Set("WWW-Authenticate", `Bearer realm="api"`)
	problem.Write(w, http.StatusUnauthorized, "unauthorized", "Unauthorized", "Authentication is required.", 0)
}
