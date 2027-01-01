package jhttp

import (
	"bytes"
	"encoding/json"
	"math"
	"mime"
	"net/http"
	"time"

	"github.com/AhmetKoca32/company-scorecard-v2/internal/jobs/app"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/platform/problem"
)

// maxBody bounds a request body.
const maxBody = 64 << 10

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

type fieldJSON struct {
	Field string `json:"field"`
	Code  string `json:"code"`
}

func writeInvalid(w http.ResponseWriter, v app.ValidationError) {
	out := struct {
		problem.Body
		Errors []fieldJSON `json:"errors"`
	}{problem.Body{Type: "/problems/invalid-fields", Title: "Invalid fields", Status: http.StatusUnprocessableEntity}, make([]fieldJSON, len(v))}
	for i, f := range v {
		out.Errors[i] = fieldJSON{f.Field, f.Code}
	}
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(http.StatusUnprocessableEntity)
	_ = json.NewEncoder(w).Encode(out)
}

func writeSaved(w http.ResponseWriter, job app.Ref) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(http.StatusConflict)
	_ = json.NewEncoder(w).Encode(struct {
		problem.Body
		Job *refJSON `json:"job"`
	}{problem.Body{Type: "/problems/already-saved", Title: "Already saved", Status: http.StatusConflict}, refOf(&job)})
}

func badRequest(w http.ResponseWriter, detail string) {
	problem.Write(w, http.StatusBadRequest, "invalid-input", "Invalid request", detail, 0)
}

// decode reads a JSON body into v, or answers the request itself and returns false.
func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	if mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mt != "application/json" {
		problem.Write(w, http.StatusUnsupportedMediaType, "unsupported-media-type", "Unsupported media type", "Content-Type must be application/json.", 0)
		return false
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody)).Decode(v); err != nil {
		badRequest(w, "The request body is not valid.")
		return false
	}
	return true
}

// Amounts are in kuruş and months are written as 2026-11, both ways.

// planJSON is a plan as a request describes it. The server works the lines out itself: those of a
// template are not taken from the screen.
type planJSON struct {
	Template string     `json:"template"`
	Start    string     `json:"start"`
	Count    int        `json:"count"`
	End      string     `json:"end"`
	Lines    []lineJSON `json:"lines"`
}

type lineJSON struct {
	Month       string `json:"month"`
	AmountKurus int64  `json:"amount_kurus"`
}

func (p planJSON) fields() app.PlanFields {
	f := app.PlanFields{Template: app.Template(p.Template), Start: p.Start, Count: p.Count, End: p.End}
	for _, l := range p.Lines {
		f.Lines = append(f.Lines, app.LineFields{Month: l.Month, Amount: app.Money(l.AmountKurus)})
	}
	return f
}

// seenJobJSON is the job a screen showed with a won quote: null for none. A request that leaves it out
// says nothing about what the user saw, and is refused.
type seenJobJSON struct {
	given bool
	job   *app.SeenJob
}

func (s *seenJobJSON) UnmarshalJSON(b []byte) error {
	s.given = true
	if bytes.Equal(b, []byte("null")) {
		return nil
	}
	var in struct {
		ID      string `json:"id"`
		Version *int   `json:"version"`
	}
	if err := json.Unmarshal(b, &in); err != nil {
		return err
	}
	if in.Version == nil {
		s.given = false
		return nil
	}
	s.job = &app.SeenJob{ID: in.ID, Version: *in.Version}
	return nil
}

type refJSON struct {
	ID     string `json:"id"`
	Number string `json:"number"`
}

func refOf(r *app.Ref) *refJSON {
	if r == nil {
		return nil
	}
	return &refJSON{r.ID, r.Number}
}

// doneJSON answers every command: the job and the quote it changed, null where there is none.
type doneJSON struct {
	Job   *refJSON `json:"job"`
	Quote *refJSON `json:"quote"`
}

// viewerJSON is what the shell of a screen shows of the signed-in user.
type viewerJSON struct {
	User struct {
		Name string `json:"name"`
		Role string `json:"role"`
	} `json:"user"`
	Organization struct {
		Name string `json:"name"`
	} `json:"organization"`
}

func viewerOf(p app.Profile) viewerJSON {
	var out viewerJSON
	out.User.Name, out.User.Role, out.Organization.Name = p.UserName, string(p.Role), p.OrganizationName
	return out
}

// calendarJSON is the organization's day, and how long it still lasts.
type calendarJSON struct {
	Today            string `json:"today"`
	DayEndsInSeconds int    `json:"day_ends_in_seconds"`
}

func calendarOf(c app.Calendar) calendarJSON {
	return calendarJSON{day(c.Today), int(math.Ceil(c.DayEndsIn.Seconds()))}
}

func day(t time.Time) string { return t.Format(time.DateOnly) }

type monthJSON struct {
	Month      string `json:"month"`
	TotalKurus int64  `json:"total_kurus"`
}

type rowJSON struct {
	refJSON
	Title       string   `json:"title"`
	Customer    string   `json:"customer"`
	AmountKurus int64    `json:"amount_kurus"`
	FirstMonth  string   `json:"first_month"`
	LastMonth   string   `json:"last_month"`
	Lines       int      `json:"lines"`
	Quote       *refJSON `json:"quote"` // null for a job without one
}

type listJSON struct {
	viewerJSON
	calendarJSON
	OwnOnly    bool        `json:"own_only"`
	MayOpen    bool        `json:"may_open"`
	View       string      `json:"view"`
	TotalKurus int64       `json:"total_kurus"`
	Months     []monthJSON `json:"months"`
	Jobs       []rowJSON   `json:"jobs"`
}

func listOf(l app.List) listJSON {
	out := listJSON{viewerJSON: viewerOf(l.Profile), calendarJSON: calendarOf(l.Calendar), OwnOnly: l.OwnOnly, MayOpen: l.MayOpen, View: string(l.View),
		TotalKurus: int64(l.Total), Months: make([]monthJSON, len(l.Months)), Jobs: make([]rowJSON, len(l.Rows))}
	for i, m := range l.Months {
		out.Months[i] = monthJSON{m.Month.String(), int64(m.Total)}
	}
	for i, r := range l.Rows {
		out.Jobs[i] = rowJSON{refJSON{r.ID, r.Number()}, r.Title, r.Customer, int64(r.Amount), r.First.String(), r.Last.String(), r.Lines, refOf(r.Quote)}
	}
	return out
}

type sourceJSON struct {
	refJSON
	Rev int `json:"rev"`
}

type cancelledJSON struct {
	On     string `json:"on"`
	By     string `json:"by"`
	Reason string `json:"reason"`
}

type detailJSON struct {
	viewerJSON
	calendarJSON
	refJSON
	Version     int         `json:"version"`
	Title       string      `json:"title"`
	Customer    string      `json:"customer"`
	AmountKurus int64       `json:"amount_kurus"`
	Status      string      `json:"status"`
	Quote       *sourceJSON `json:"quote"` // null for a job without one
	Plan        struct {
		Template string     `json:"template"`
		Lines    []lineJSON `json:"lines"`
	} `json:"plan"`
	OpenedBy  string         `json:"opened_by"`
	OpenedOn  string         `json:"opened_on"`
	Cancelled *cancelledJSON `json:"cancelled"` // null while active
	Actions   struct {
		ChangePlan bool `json:"change_plan"`
		Cancel     bool `json:"cancel"`
	} `json:"actions"`
}

func detailOf(d app.Detail) detailJSON {
	out := detailJSON{viewerJSON: viewerOf(d.Profile), calendarJSON: calendarOf(d.Calendar), refJSON: refJSON{d.ID, d.Number()}, Version: d.Version,
		Title: d.Title, Customer: d.Customer, AmountKurus: int64(d.Amount), Status: string(d.Status), OpenedBy: d.Opener, OpenedOn: day(d.OpenedOn)}
	if q := d.Quote; q != nil {
		out.Quote = &sourceJSON{refJSON{q.ID, q.Number}, d.QuoteRev}
	}
	out.Plan.Template, out.Plan.Lines = string(d.Plan.Template), make([]lineJSON, len(d.Plan.Lines))
	for i, l := range d.Plan.Lines {
		out.Plan.Lines[i] = lineJSON{l.Month.String(), int64(l.Amount)}
	}
	if c := d.Cancelled; c != nil {
		out.Cancelled = &cancelledJSON{day(c.On), c.By, c.Reason}
	}
	out.Actions.ChangePlan, out.Actions.Cancel = d.MayChangePlan, d.MayCancel
	return out
}
