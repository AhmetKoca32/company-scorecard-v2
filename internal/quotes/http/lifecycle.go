package qhttp

import (
	"net/http"

	"github.com/AhmetKoca32/company-scorecard-v2/internal/platform/problem"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/quotes/app"
)

func (h *Handler) quoteDetail(w http.ResponseWriter, r *http.Request, a app.Actor) {
	d, err := h.o.Service.QuoteDetail(r.Context(), a, r.PathValue("id"))
	if err != nil {
		h.fail(w, r, a, err)
		return
	}
	writeJSON(w, http.StatusOK, detailOf(d))
}

func (h *Handler) closedQuotes(w http.ResponseWriter, r *http.Request, a app.Actor) {
	l, err := h.o.Service.ClosedQuotes(r.Context(), a, r.URL.Query().Get("quarter"))
	if err != nil {
		h.fail(w, r, a, err)
		return
	}
	writeJSON(w, http.StatusOK, closedOf(l))
}

// seenJSON is the version of the quote the user's screen showed. Without it a request is refused:
// taking 0 for a missing one would change a quote nobody looked at.
type seenJSON struct {
	Version *int `json:"version"`
}

func changeInput(w http.ResponseWriter, r *http.Request, s seenJSON) (app.ChangeInput, bool) {
	if s.Version == nil {
		problem.Write(w, http.StatusBadRequest, "invalid-input", "Invalid request", "version is required.", 0)
		return app.ChangeInput{}, false
	}
	return app.ChangeInput{QuoteID: r.PathValue("id"), Version: *s.Version, RequestKey: r.Header.Get(requestKeyHeader)}, true
}

func (h *Handler) sendQuote(w http.ResponseWriter, r *http.Request, a app.Actor) {
	var body seenJSON
	if !decode(w, r, &body) {
		return
	}
	in, ok := changeInput(w, r, body)
	if !ok {
		return
	}
	res, err := h.o.Service.SendQuote(r.Context(), a, in)
	h.changed(w, r, a, res, err)
}

func (h *Handler) reviseQuote(w http.ResponseWriter, r *http.Request, a app.Actor) {
	var body struct {
		seenJSON
		AmountKurus int64  `json:"amount_kurus"`
		ValidUntil  string `json:"valid_until"`
		Note        string `json:"note"`
	}
	if !decode(w, r, &body) {
		return
	}
	in, ok := changeInput(w, r, body.seenJSON)
	if !ok {
		return
	}
	res, err := h.o.Service.ReviseQuote(r.Context(), a, in, app.RevisionFields{Amount: app.Money(body.AmountKurus), ValidUntil: body.ValidUntil, Note: body.Note})
	h.changed(w, r, a, res, err)
}

func (h *Handler) closeQuote(w http.ResponseWriter, r *http.Request, a app.Actor) {
	var body struct {
		seenJSON
		Outcome string `json:"outcome"`
		Reason  string `json:"reason"`
		Note    string `json:"note"`
	}
	if !decode(w, r, &body) {
		return
	}
	in, ok := changeInput(w, r, body.seenJSON)
	if !ok {
		return
	}
	res, err := h.o.Service.CloseQuote(r.Context(), a, in, app.CloseFields{Outcome: app.QuoteStatus(body.Outcome), Reason: app.LossReason(body.Reason), Note: body.Note})
	h.changed(w, r, a, res, err)
}

type changeJSON struct {
	Operation string `json:"operation"`
	Rev       int    `json:"rev"`
}

// changed answers a stored change with what this request did and the quote as it is now.
func (h *Handler) changed(w http.ResponseWriter, r *http.Request, a app.Actor, res app.ChangeResult, err error) {
	if err != nil {
		h.fail(w, r, a, err)
		return
	}
	writeJSON(w, http.StatusOK, struct {
		Change changeJSON `json:"change"`
		Quote  detailJSON `json:"quote"`
	}{changeJSON{string(res.Change.Operation), res.Change.Rev}, detailOf(res.Detail)})
}

type revisionJSON struct {
	Rev         int     `json:"rev"`
	AmountKurus int64   `json:"amount_kurus"`
	ValidUntil  string  `json:"valid_until"`
	Note        *string `json:"note"` // null on R0
	Author      string  `json:"author"`
	AddedOn     string  `json:"added_on"`
}

type closingJSON struct {
	Outcome string  `json:"outcome"`
	On      string  `json:"on"`
	Reason  *string `json:"reason"`
	Note    *string `json:"note"`
	By      string  `json:"by"`
}

type undoneJSON struct {
	On     string `json:"on"`
	By     string `json:"by"`
	Reason string `json:"reason"`
}

// jobRefJSON carries the job's version: undoing a win names the job the screen showed.
type jobRefJSON struct {
	ID      string `json:"id"`
	Number  string `json:"number"`
	Version int    `json:"version"`
}

type detailJSON struct {
	viewerJSON
	datesJSON
	quoteRefJSON
	Version     int            `json:"version"`
	Rev         int            `json:"rev"`
	Title       string         `json:"title"`
	Customer    string         `json:"customer"`
	AmountKurus int64          `json:"amount_kurus"`
	Status      string         `json:"status"`
	DaysLeft    *int           `json:"days_left"` // null once concluded
	Responsible string         `json:"responsible"`
	OpenedOn    string         `json:"opened_on"`
	StatusSince string         `json:"status_since"`
	Revisions   []revisionJSON `json:"revisions"`
	Closing     *closingJSON   `json:"closing"`
	Undone      *undoneJSON    `json:"undone"` // null unless a win was taken back
	Job         *jobRefJSON    `json:"job"`    // the active one
	Actions     struct {
		Send     bool     `json:"send"`
		Revise   bool     `json:"revise"`
		Outcomes []string `json:"outcomes"`
		OpenJob  bool     `json:"open_job"`
		UndoWin  bool     `json:"undo_win"`
	} `json:"actions"`
}

func orNull(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func detailOf(d app.Detail) detailJSON {
	out := detailJSON{viewerJSON: viewerOf(d.Profile), datesJSON: datesOf(d.Dates), quoteRefJSON: quoteRefJSON{d.ID, d.Number()},
		Version: d.Version, Rev: d.Rev, Title: d.Title, Customer: d.CustomerTitle, AmountKurus: int64(d.Amount), Status: string(d.Status),
		Responsible: d.Responsible, OpenedOn: day(d.OpenedOn), StatusSince: day(d.StatusSince), Revisions: make([]revisionJSON, len(d.Revisions))}
	for i, r := range d.Revisions {
		out.Revisions[i] = revisionJSON{r.Rev, int64(r.Amount), day(r.ValidUntil), orNull(r.Note), r.Author, day(r.On)}
	}
	if d.Status.Concluded() {
		if c := d.Closing; c != nil {
			out.Closing = &closingJSON{string(c.To), day(c.On), orNull(string(c.Reason)), orNull(c.Note), c.By}
		}
	} else {
		out.DaysLeft = &d.DaysLeft
	}
	if u := d.Undone; u != nil {
		out.Undone = &undoneJSON{day(u.On), u.By, u.Note}
	}
	if j := d.Job; j != nil {
		out.Job = &jobRefJSON{j.ID, j.Number, j.Version}
	}
	out.Actions.OpenJob, out.Actions.UndoWin = d.MayOpenJob, d.MayUndoWin
	out.Actions.Send, out.Actions.Revise, out.Actions.Outcomes = d.MaySend, d.MayRevise, make([]string, len(d.Outcomes))
	for i, o := range d.Outcomes {
		out.Actions.Outcomes[i] = string(o)
	}
	return out
}

type sumJSON struct {
	TotalKurus int64 `json:"total_kurus"`
	Count      int   `json:"count"`
}

type closedRowJSON struct {
	quoteRefJSON
	Rev         int    `json:"rev"`
	Title       string `json:"title"`
	Customer    string `json:"customer"`
	AmountKurus int64  `json:"amount_kurus"`
	Outcome     string `json:"outcome"`
	ClosedOn    string `json:"closed_on"`
}

type rateJSON struct {
	ByCount  int `json:"by_count"`
	ByAmount int `json:"by_amount"`
}

type closedJSON struct {
	viewerJSON
	OwnOnly   bool            `json:"own_only"`
	Quarter   string          `json:"quarter"`
	Quarters  []string        `json:"quarters"` // the present one first
	Won       sumJSON         `json:"won"`
	Lost      sumJSON         `json:"lost"`
	Abandoned sumJSON         `json:"abandoned"`
	WinRate   *rateJSON       `json:"win_rate"` // null when nothing was won or lost
	Quotes    []closedRowJSON `json:"quotes"`
}

func closedOf(l app.ClosedList) closedJSON {
	r := l.Record
	out := closedJSON{viewerJSON: viewerOf(l.Profile), OwnOnly: l.OwnOnly, Quarter: l.Quarter.String(), Quarters: make([]string, len(l.Quarters)),
		Won: sumJSON{int64(r.Won.Total), r.Won.Count}, Lost: sumJSON{int64(r.Lost.Total), r.Lost.Count}, Abandoned: sumJSON{int64(r.Abandoned.Total), r.Abandoned.Count},
		Quotes: make([]closedRowJSON, len(l.Rows))}
	for i, q := range l.Quarters {
		out.Quarters[i] = q.String()
	}
	if l.Rate != nil {
		out.WinRate = &rateJSON{l.Rate.ByCount, l.Rate.ByAmount}
	}
	for i, q := range l.Rows {
		out.Quotes[i] = closedRowJSON{quoteRefJSON{q.ID, q.Number()}, q.Rev, q.Title, q.CustomerTitle, int64(q.Amount), string(q.Status), day(q.ClosedOn)}
	}
	return out
}
