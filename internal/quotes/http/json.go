package qhttp

import (
	"encoding/json"
	"math"
	"mime"
	"net/http"
	"time"

	"github.com/AhmetKoca32/company-scorecard-v2/internal/platform/problem"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/quotes/app"
)

// maxBody bounds a request body.
const maxBody = 64 << 10

const dateLayout = "2006-01-02"

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// detailed is a problem body with what the screen needs to go on.
type detailed struct {
	problem.Body
	Errors   []fieldJSON   `json:"errors,omitempty"`
	Customer *customerJSON `json:"customer,omitempty"`
	Quote    *quoteRefJSON `json:"quote,omitempty"`
}

func writeProblem(w http.ResponseWriter, status int, slug, title string, d detailed) {
	d.Body = problem.Body{Type: "/problems/" + slug, Title: title, Status: status}
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(d)
}

type fieldJSON struct {
	Field string `json:"field"`
	Code  string `json:"code"`
}

func fieldsOf(v app.ValidationError) []fieldJSON {
	out := make([]fieldJSON, len(v))
	for i, f := range v {
		out[i] = fieldJSON{f.Field, f.Code}
	}
	return out
}

// decode reads a JSON body into v, or answers the request itself and returns false.
func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	if mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mt != "application/json" {
		problem.Write(w, http.StatusUnsupportedMediaType, "unsupported-media-type", "Unsupported media type", "Content-Type must be application/json.", 0)
		return false
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody)).Decode(v); err != nil {
		problem.Write(w, http.StatusBadRequest, "invalid-input", "Invalid request", "The request body is not valid.", 0)
		return false
	}
	return true
}

type customerJSON struct {
	ID          string   `json:"id"`
	Title       string   `json:"title"`
	ContactName string   `json:"contact_name"`
	Email       string   `json:"email"`
	Phone       string   `json:"phone"`
	Tags        []string `json:"tags"`
}

func customerOf(c app.Customer) customerJSON {
	tags := c.Tags
	if tags == nil {
		tags = []string{}
	}
	return customerJSON{c.ID, c.Title, c.ContactName, c.Email, c.Phone, tags}
}

type quoteRefJSON struct {
	ID     string `json:"id"`
	Number string `json:"number"`
}

// Amounts are in kuruş.
type quoteJSON struct {
	quoteRefJSON
	Rev         int    `json:"rev"`
	Title       string `json:"title"`
	Customer    string `json:"customer"`
	AmountKurus int64  `json:"amount_kurus"`
	Status      string `json:"status"`
	ValidUntil  string `json:"valid_until"`
	DaysLeft    int    `json:"days_left"`
	AgeDays     int    `json:"age_days"`
}

type groupJSON struct {
	Group      string `json:"group"`
	TotalKurus int64  `json:"total_kurus"`
	Count      int    `json:"count"`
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

// datesJSON are the days a form works with, and how long today still lasts on the organization's clock.
type datesJSON struct {
	Today             string `json:"today"`
	DefaultValidUntil string `json:"default_valid_until"`
	LastValidUntil    string `json:"last_valid_until"`
	DayEndsInSeconds  int    `json:"day_ends_in_seconds"`
}

func datesOf(d app.Dates) datesJSON {
	return datesJSON{day(d.Today), day(d.DefaultValidUntil), day(d.LastValidUntil), int(math.Ceil(d.DayEndsIn.Seconds()))}
}

func day(t time.Time) string { return t.Format(dateLayout) }

type listJSON struct {
	viewerJSON
	datesJSON
	OwnOnly    bool        `json:"own_only"`
	MayOpen    bool        `json:"may_open"`
	HasClosed  bool        `json:"has_closed"`
	TotalKurus int64       `json:"total_kurus"`
	Count      int         `json:"count"`
	Expiry     []groupJSON `json:"expiry"`
	Quotes     []quoteJSON `json:"quotes"`
}

func listOf(l app.List) listJSON {
	out := listJSON{viewerJSON: viewerOf(l.Profile), datesJSON: datesOf(l.Dates), OwnOnly: l.OwnOnly, MayOpen: l.MayOpen, HasClosed: l.HasClosed,
		TotalKurus: int64(l.Summary.Total), Count: l.Summary.Count,
		Expiry: make([]groupJSON, len(l.Summary.Groups)), Quotes: make([]quoteJSON, len(l.Rows))}
	for i, g := range l.Summary.Groups {
		out.Expiry[i] = groupJSON{string(g.Group), int64(g.Total), g.Count}
	}
	for i, r := range l.Rows {
		out.Quotes[i] = quoteJSON{quoteRefJSON{r.ID, r.Number()}, r.Rev, r.Title, r.CustomerTitle, int64(r.Amount), string(r.Status),
			day(r.ValidUntil), r.DaysLeft, r.AgeDays}
	}
	return out
}
