// Package schttp serves the scorecard over HTTP.
package schttp

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/AhmetKoca32/company-scorecard-v2/internal/platform/problem"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/platform/server"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/scorecard/app"
)

// timeout bounds one request, the session lookup of Auth included; the screen gives up after 10
// seconds, so the server answers before that.
const timeout = 5 * time.Second

// Service is the query the handler serves.
type Service interface {
	Get(ctx context.Context, v app.Viewer) (app.Result, error)
}

// Options configure Handler. Auth and Viewer belong to the identity module, which this package may
// not import (docs/architecture.md, rule 4); cmd/api passes them in.
type Options struct {
	Service Service
	// Auth lets a request through only with a valid session.
	Auth func(http.Handler) http.Handler
	// Viewer reads the session Auth put in the context; false when there is none.
	Viewer func(context.Context) (app.Viewer, bool)
	Log    *slog.Logger
}

// Handler serves the scorecard endpoint.
type Handler struct{ o Options }

// New returns a Handler. It refuses missing parts, so an unauthenticated route cannot be wired.
func New(o Options) (*Handler, error) {
	if o.Service == nil || o.Auth == nil || o.Viewer == nil {
		return nil, errors.New("scorecard: http handler needs Service, Auth and Viewer")
	}
	if o.Log == nil {
		o.Log = slog.Default()
	}
	return &Handler{o}, nil
}

// Routes registers the endpoint on mux.
func (h *Handler) Routes(mux *http.ServeMux) {
	mux.Handle("GET /api/v1/scorecard", limit(h.o.Auth(http.HandlerFunc(h.get))))
}

// limit gives the whole chain behind it one deadline.
func limit(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), timeout)
		defer cancel()
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

type userJSON struct {
	Name string `json:"name"`
	Role string `json:"role"`
}

type organizationJSON struct {
	Name string `json:"name"`
}

type periodJSON struct {
	Year    int    `json:"year"`
	Quarter int    `json:"quarter"`
	Month   string `json:"month"` // YYYY-MM on the organization's calendar
}

// openQuotesJSON is the value (in kuruş) and the number of the open quotes.
type openQuotesJSON struct {
	TotalKurus int64 `json:"total_kurus"`
	Count      int   `json:"count"`
}

// heroesJSON holds amounts in kuruş; null means "no data", which is not 0.
type heroesJSON struct {
	QuarterTarget *int64          `json:"quarter_target"`
	OpenQuotes    *openQuotesJSON `json:"open_quotes"`
	MonthNet      *int64          `json:"month_net"`
	Overdue       *int64          `json:"overdue"`
}

type scorecardJSON struct {
	User               userJSON         `json:"user"`
	Organization       organizationJSON `json:"organization"`
	Period             periodJSON       `json:"period"`
	Heroes             heroesJSON       `json:"heroes"`
	TargetChart        []struct{}       `json:"target_chart"`
	OverdueCollections []struct{}       `json:"overdue_collections"`
	ExpenseBreakdown   []struct{}       `json:"expense_breakdown"`
}

// get reads nothing the client sends but the session: the organization cannot be chosen by a header,
// a query or a body.
func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	ctx := r.Context()
	v, ok := h.o.Viewer(ctx)
	if !ok {
		unauthorized(w)
		return
	}
	res, err := h.o.Service.Get(ctx, v)
	switch {
	case err == nil:
	case errors.Is(err, app.ErrViewerUnknown):
		unauthorized(w)
		return
	case errors.Is(err, app.ErrForbidden):
		problem.Write(w, http.StatusForbidden, "forbidden", "Forbidden", "", 0)
		return
	default:
		h.o.Log.ErrorContext(ctx, "scorecard failed", "request_id", server.RequestID(ctx), "tenant_id", v.OrganizationID, "err", err)
		problem.Write(w, http.StatusInternalServerError, "internal", "Internal error", "", 0)
		return
	}
	s := res.Scorecard
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(scorecardJSON{
		User:         userJSON{Name: res.Header.UserName, Role: res.Header.Role},
		Organization: organizationJSON{Name: res.Header.OrganizationName},
		Period:       periodJSON{Year: s.Period.Year, Quarter: s.Period.Quarter, Month: s.Period.MonthKey()},
		Heroes:       heroesJSON{QuarterTarget: s.Heroes.QuarterTarget, OpenQuotes: (*openQuotesJSON)(s.Heroes.OpenQuotes), MonthNet: s.Heroes.MonthNet, Overdue: s.Heroes.Overdue},
		TargetChart:  s.TargetChart, OverdueCollections: s.OverdueCollections, ExpenseBreakdown: s.ExpenseBreakdown,
	})
}

func unauthorized(w http.ResponseWriter) {
	w.Header().Set("WWW-Authenticate", `Bearer realm="api"`)
	problem.Write(w, http.StatusUnauthorized, "unauthorized", "Unauthorized", "Authentication is required.", 0)
}
