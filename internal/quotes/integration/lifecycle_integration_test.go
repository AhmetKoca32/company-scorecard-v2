//go:build integration

package integration_test

import (
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/AhmetKoca32/company-scorecard-v2/internal/identity/domain"
)

type detail struct {
	ID, Number, Title, Customer, Status string
	Version, Rev                        int
	Amount                              int64 `json:"amount_kurus"`
	DaysLeft                            *int  `json:"days_left"`
	Responsible                         string
	OpenedOn                            string `json:"opened_on"`
	StatusSince                         string `json:"status_since"`
	Revisions                           []struct {
		Rev        int
		Amount     int64  `json:"amount_kurus"`
		ValidUntil string `json:"valid_until"`
		Note       *string
		Author     string
		AddedOn    string `json:"added_on"`
	}
	Closing *struct {
		Outcome, On, By string
		Reason, Note    *string
	}
	Actions struct {
		Send, Revise bool
		UndoWin      bool `json:"undo_win"`
		Outcomes     []string
	}
}

type changed struct {
	Change struct {
		Operation string
		Rev       int
	}
	Quote detail
}

type closedList struct {
	OwnOnly              bool `json:"own_only"`
	Quarter              string
	Quarters             []string
	Won, Lost, Abandoned struct {
		Total int64 `json:"total_kurus"`
		Count int
	}
	WinRate *struct {
		ByCount  int `json:"by_count"`
		ByAmount int `json:"by_amount"`
	} `json:"win_rate"`
	Quotes []struct {
		Number, Outcome string
		Rev             int
		Amount          int64  `json:"amount_kurus"`
		ClosedOn        string `json:"closed_on"`
	}
}

func (s *stack) detail(t *testing.T, u user, id string) detail {
	t.Helper()
	a := s.get(t, u, quotesPath+"/"+id)
	if a.code != http.StatusOK {
		t.Fatalf("detail: %d %s", a.code, a.body)
	}
	var d detail
	a.json(t, &d)
	return d
}

func (s *stack) closed(t *testing.T, u user, quarter string) closedList {
	t.Helper()
	a := s.get(t, u, quotesPath+"/closed?quarter="+quarter)
	if a.code != http.StatusOK {
		t.Fatalf("closed: %d %s", a.code, a.body)
	}
	var l closedList
	a.json(t, &l)
	return l
}

func (l closedList) numbers() string {
	var out []string
	for _, q := range l.Quotes {
		out = append(out, q.Number)
	}
	return strings.Join(out, " ")
}

// What the bodies of the three changes hold besides the version.
const (
	revise450 = `"amount_kurus":45000000,"valid_until":"2027-02-28","note":"kapsam büyüdü"`
	won       = `"plan":{"template":"single","start":"2027-01"}` // a win opens a job
	lostPrice = `"outcome":"lost","reason":"price"`
	abandoned = `"outcome":"abandoned"`
)

// pathOf is where a conclusion is sent.
func pathOf(fields string) string {
	if strings.HasPrefix(fields, won) {
		return "win"
	}
	return "close"
}

func body(version int, fields string) string {
	if fields != "" {
		fields = "," + fields
	}
	return fmt.Sprintf(`{"version":%d%s}`, version, fields)
}

// change makes a change on the present version and expects it to be stored. The answer of a win names the
// quote and its job, so what it did to the quote is read from the detail and the stored change.
func (s *stack) change(t *testing.T, u user, id, what, fields string) changed {
	t.Helper()
	a := s.send(t, u, http.MethodPost, quotesPath+"/"+id+"/"+what, s.newKey(), body(s.detail(t, u, id).Version, fields))
	if a.code != http.StatusOK {
		t.Fatalf("%s: %d %s", what, a.code, a.body)
	}
	var c changed
	if what != "win" {
		a.json(t, &c)
		return c
	}
	c.Quote = s.detail(t, u, id)
	if err := s.admin.QueryRow(t.Context(), `select operation, rev from quote_changes where quote_id = $1 and version = $2`, id, c.Quote.Version).
		Scan(&c.Change.Operation, &c.Change.Rev); err != nil {
		t.Fatal(err)
	}
	return c
}

// quote opens a quote and returns its id.
func (s *stack) quote(t *testing.T, u user, customer string, lira int64, until string) string {
	t.Helper()
	number := s.open(t, u, customer, "Depo", lira, until)
	for _, q := range s.list(t, u).Quotes {
		if q.Number == number {
			return q.ID
		}
	}
	t.Fatalf("%s is not listed", number)
	return ""
}

// into brings a new draft to a state.
func (s *stack) into(t *testing.T, u user, id, status string) {
	t.Helper()
	steps := map[string][][2]string{
		"draft": {}, "sent": {{"send", ""}}, "revising": {{"send", ""}, {"revisions", revise450}},
		"won": {{"send", ""}, {"win", won}}, "lost": {{"send", ""}, {"close", lostPrice}}, "abandoned": {{"close", abandoned}},
	}[status]
	for _, c := range steps {
		s.change(t, u, id, c[0], c[1])
	}
	if got := s.detail(t, u, id).Status; got != status {
		t.Fatalf("the quote is %s, want %s", got, status)
	}
}

var (
	states     = []string{"draft", "sent", "revising", "won", "lost", "abandoned"}
	operations = []struct{ name, path, fields string }{{"send", "send", ""}, {"revise", "revisions", revise450}, {"won", "win", won}, {"lost", "close", lostPrice}, {"abandoned", "close", abandoned}}
	// transitions is the table of the spec; what is missing is refused.
	transitions = map[string]string{
		"draft send": "sent", "draft revise": "draft", "draft abandoned": "abandoned",
		"sent revise": "revising", "sent won": "won", "sent lost": "lost", "sent abandoned": "abandoned",
		"revising send": "sent", "revising revise": "revising", "revising lost": "lost", "revising abandoned": "abandoned",
	}
)

func acme(t *testing.T) (*stack, user, string) {
	t.Helper()
	s := start(t)
	u := s.user(t, s.org(t, "Acme", ""), "o@example.com", domain.RoleOwner)
	return s, u, s.customer(t, u, "Aras")
}

// AC-1
func TestIntegrationQuoteTransitions(t *testing.T) {
	s, u, c := acme(t)
	for _, from := range states {
		for _, op := range operations {
			want, ok := transitions[from+" "+op.name]
			if !ok {
				continue
			}
			id := s.quote(t, u, c, 395_000, "2027-01-31")
			s.into(t, u, id, from)
			before := s.detail(t, u, id)
			got := s.change(t, u, id, op.path, op.fields)
			rev := before.Rev
			if op.name == "revise" {
				rev++
			}
			if got.Quote.Status != want || got.Change.Operation != op.name || got.Change.Rev != rev || got.Quote.Rev != rev || got.Quote.Version != before.Version+1 {
				t.Errorf("%s, %s: %+v", from, op.name, got)
			}
			if again := s.detail(t, u, id); again.Status != want || again.Version != got.Quote.Version {
				t.Errorf("%s, %s: read again %+v", from, op.name, again)
			}
		}
	}
	// an expired quote is marked, and concluded, like any other
	id := s.quote(t, u, c, 1, "2027-01-02")
	s.clock.Advance(5 * 24 * time.Hour)
	if d := s.change(t, u, id, "send", "").Quote; d.Status != "sent" || d.DaysLeft == nil || *d.DaysLeft >= 0 {
		t.Errorf("an expired draft: %+v", d)
	}
	if d := s.change(t, u, id, "win", won).Quote; d.Status != "won" {
		t.Errorf("an expired sent quote: %+v", d)
	}
}

// AC-2
func TestIntegrationRefusedTransitionsChangeNothing(t *testing.T) {
	s, u, c := acme(t)
	everything := func(id string) string {
		var out string
		if err := s.admin.QueryRow(t.Context(), `select (select q::text from quotes q where id = $1)
			|| (select string_agg(r::text, '') from quote_revisions r where quote_id = $1)
			|| coalesce((select string_agg(h::text, '') from quote_changes h where quote_id = $1), '')
			|| (select count(*) from event_log)`, id).Scan(&out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	refused := 0
	for _, from := range states {
		id := s.quote(t, u, c, 395_000, "2027-01-31")
		s.into(t, u, id, from)
		version, before := s.detail(t, u, id).Version, everything(id)
		for _, op := range operations {
			if _, ok := transitions[from+" "+op.name]; ok {
				continue
			}
			refused++
			a := s.send(t, u, http.MethodPost, quotesPath+"/"+id+"/"+op.path, s.newKey(), body(version, op.fields))
			if a.code != http.StatusConflict || !strings.Contains(a.body, "transition-not-allowed") {
				t.Errorf("%s, %s: %d %s", from, op.name, a.code, a.body)
			}
		}
		if everything(id) != before {
			t.Errorf("%s: a refused operation changed something", from)
		}
		if from == "won" { // only the undoing of the win gets through, and it takes one step
			for _, set := range []string{"status = 'lost', version = version + 1", "status = 'won', version = version + 1", "status = 'sent', version = version + 1, title = 'x'"} {
				if _, err := s.admin.Exec(t.Context(), `update quotes set `+set+` where id = $1`, id); err == nil {
					t.Errorf("won: the owner may %s", set)
				}
			}
			if _, err := s.admin.Exec(t.Context(), `update quotes set status = 'sent', version = version + 2 where id = $1`, id); err == nil || !strings.Contains(err.Error(), "raises its version by one") {
				t.Errorf("won: a version may not skip: %v", err)
			}
		} else if slices.Contains([]string{"lost", "abandoned"}, from) {
			if _, err := s.admin.Exec(t.Context(), `update quotes set status = 'sent', version = version + 1 where id = $1`, id); err == nil || !strings.Contains(err.Error(), "concluded quote cannot change") {
				t.Errorf("%s: the owner's statement: %v", from, err)
			}
		} else if _, err := s.admin.Exec(t.Context(), `update quotes set version = version + 2 where id = $1`, id); err == nil || !strings.Contains(err.Error(), "raises its version by one") {
			t.Errorf("%s: a version may not skip: %v", from, err)
		}
	}
	if refused != 6*5-len(transitions) {
		t.Errorf("%d cells tried", refused)
	}
}

// AC-3
func TestIntegrationRevisionKeepsTheChain(t *testing.T) {
	s, u, c := acme(t)
	id := s.quote(t, u, c, 395_000, "2027-01-31")
	s.change(t, u, id, "revisions", revise450)
	first := s.detail(t, u, id).Revisions
	// the same amount and day again: only the scope changed, and the note says so
	d := s.change(t, u, id, "revisions", strings.Replace(revise450, "kapsam büyüdü", "eğitim eklendi", 1)).Quote
	if len(d.Revisions) != 3 || d.Rev != 2 || d.Revisions[0].Rev != 2 || *d.Revisions[0].Note != "eğitim eklendi" {
		t.Fatalf("%+v", d)
	}
	if fmt.Sprint(d.Revisions[1].Amount, *d.Revisions[1].Note, d.Revisions[1].ValidUntil) != fmt.Sprint(first[0].Amount, *first[0].Note, first[0].ValidUntil) {
		t.Errorf("R1 changed: %+v, was %+v", d.Revisions[1], first[0])
	}
	if r := d.Revisions[2]; r.Rev != 0 || r.Amount != 39_500_000 || r.ValidUntil != "2027-01-31" || r.Note != nil {
		t.Errorf("R0 changed: %+v", r)
	}
}

// AC-3, AC-5, AC-6: the database holds the notes and reasons to the rules by itself.
func TestIntegrationRevisionNeedsANote(t *testing.T) {
	s, u, c := acme(t)
	id := s.quote(t, u, c, 1, "2027-01-31")
	bare := `insert into quote_revisions (organization_id, quote_id, rev, amount_kurus, valid_until, created_by, created_at, note) values ($1, $2, $3, 100, '2027-01-31', $4, now(), $5)`
	long, text := strings.Repeat("ş", 501), func(v string) *string { return &v }
	for name, v := range map[string]struct {
		rev  int
		note *string
	}{"R1 without a note": {1, nil}, "R1 with an empty one": {1, text("")}, "R1 with 501": {1, &long}, "R0 with a note": {0, text("x")}} {
		if _, err := s.admin.Exec(t.Context(), bare, u.org, id, v.rev, u.id, v.note); sqlState(err) != "23514" {
			t.Errorf("%s: %v", name, err)
		}
	}
	s.exec(t, bare, u.org, id, 1, u.id, strings.Repeat("ş", 500))

	change := `insert into quote_changes (organization_id, quote_id, version, operation, from_status, to_status, rev, reason, note, actor_id, request_key, created_at)
		values ($1, $2, 1, $3, 'sent', $4, 0, $5, $6, $7, gen_random_uuid(), now())`
	for name, v := range map[string]struct {
		op, to       string
		reason, note *string
	}{
		"lost without a reason":   {"lost", "lost", nil, nil},
		"lost, unknown reason":    {"lost", "lost", text("weather"), nil},
		"lost, other, no note":    {"lost", "lost", text("other"), nil},
		"won with a reason":       {"won", "won", text("price"), nil},
		"won, but another state":  {"won", "lost", nil, nil},
		"sending that concludes":  {"send", "won", nil, nil},
		"an empty note":           {"won", "won", nil, text("")},
		"a note of 501":           {"won", "won", nil, &long},
		"an operation that isn't": {"reopen", "sent", nil, nil},
	} {
		if _, err := s.admin.Exec(t.Context(), change, u.org, id, v.op, v.to, v.reason, v.note, u.id); sqlState(err) != "23514" {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// AC-4
func TestIntegrationLastRevisionCounts(t *testing.T) {
	s, u, c := acme(t)
	id := s.quote(t, u, c, 395_000, "2027-01-05")
	s.change(t, u, id, "send", "")
	d := s.change(t, u, id, "revisions", revise450).Quote
	l := s.list(t, u)
	if d.Amount != 45_000_000 || *d.DaysLeft != 58 || l.Total != 45_000_000 || l.Quotes[0].Amount != 45_000_000 || l.Quotes[0].Rev != 1 ||
		l.Quotes[0].ValidUntil != "2027-02-28" || l.Quotes[0].Status != "revising" || l.Quotes[0].DaysLeft != 58 {
		t.Errorf("detail %+v, list %+v", d, l)
	}
	for _, g := range l.Expiry {
		if want := map[bool]int64{true: 45_000_000}[g.Group == "from_15"]; g.Total != want {
			t.Errorf("%s: %d, want %d", g.Group, g.Total, want)
		}
	}
	if got := s.openHero(t, u); got != hero(450_000, 1) {
		t.Errorf("scorecard: %s", got)
	}
	s.change(t, u, id, "close", lostPrice)
	if got := s.closed(t, u, ""); got.Lost.Total != 45_000_000 || got.Quotes[0].Amount != 45_000_000 || got.Quotes[0].Rev != 1 {
		t.Errorf("lost while being revised: %+v", got)
	}
}

// AC-6
func TestIntegrationCloseStoresReasonAndNote(t *testing.T) {
	s, u, c := acme(t)
	str := func(p *string) string {
		if p == nil {
			return "-"
		}
		return *p
	}
	for fields, want := range map[string]string{
		won: "won - -", won + `,"note":" gelecek\nyıl "`: "won - gelecek yıl", abandoned + `,"note":" bütçe\nyok "`: "abandoned - bütçe yok", lostPrice: "lost price -",
		`"outcome":"lost","reason":"competitor","note":""`: "lost competitor -", `"outcome":"lost","reason":"timing"`: "lost timing -",
		`"outcome":"lost","reason":"other","note":"` + strings.Repeat("ş", 500) + `"`: "lost other " + strings.Repeat("ş", 500),
	} {
		id := s.quote(t, u, c, 1, "2027-01-31")
		s.change(t, u, id, "send", "")
		s.change(t, u, id, pathOf(fields), fields)
		d := s.detail(t, u, id)
		if d.Closing == nil || d.Closing.Outcome+" "+str(d.Closing.Reason)+" "+str(d.Closing.Note) != want {
			t.Errorf("%.60s: %+v", fields, d.Closing)
		}
	}
	id := s.quote(t, u, c, 1, "2027-01-31")
	s.change(t, u, id, "send", "")
	for _, fields := range []string{`"outcome":"lost"`, `"outcome":"lost","reason":"weather"`, `"outcome":"lost","reason":"other"`, won + `,"reason":"price"`, won + `,"note":"` + strings.Repeat("ş", 501) + `"`} {
		if a := s.send(t, u, http.MethodPost, quotesPath+"/"+id+"/"+pathOf(fields), s.newKey(), body(1, fields)); a.code != http.StatusUnprocessableEntity {
			t.Errorf("%.60s: %d %s", fields, a.code, a.body)
		}
	}
	if d := s.detail(t, u, id); d.Status != "sent" || d.Version != 1 {
		t.Errorf("a refused conclusion changed the quote: %+v", d)
	}
}

// AC-8
func TestIntegrationClosedLeavesThePipeline(t *testing.T) {
	s, u, c := acme(t)
	ids := map[string]string{}
	for i, state := range states {
		ids[state] = s.quote(t, u, c, int64(1)<<i, "2027-01-31")
		if state == "revising" { // keeps its amount, so the sums below stay readable
			s.change(t, u, ids[state], "send", "")
			s.change(t, u, ids[state], "revisions", `"amount_kurus":400,"valid_until":"2027-01-31","note":"x"`)
			continue
		}
		s.into(t, u, ids[state], state)
	}
	check := func(lira int64, count int) {
		t.Helper()
		l := s.list(t, u)
		var groups int64
		for _, g := range l.Expiry {
			groups += g.Total
		}
		want := hero(lira, count)
		if count == 0 {
			want = "null"
		}
		if l.Total != lira*100 || groups != lira*100 || l.Count != count || len(l.Quotes) != count || s.openHero(t, u) != want {
			t.Errorf("want %d lira in %d: %+v, scorecard %s", lira, count, l, s.openHero(t, u))
		}
	}
	check(1+2+4, 3) // draft, sent, revising
	s.change(t, u, ids["draft"], "close", abandoned)
	check(2+4, 2)
	s.change(t, u, ids["sent"], "win", won)
	check(4, 1)
	s.change(t, u, ids["revising"], "close", lostPrice)
	check(0, 0)
	if !s.list(t, u).HasClosed {
		t.Error("the empty list must know that there are concluded quotes")
	}
}

// AC-10
func TestIntegrationClosedByQuarter(t *testing.T) {
	s := start(t)
	ist := s.user(t, s.org(t, "Istanbul", "Europe/Istanbul"), "ist@example.com", domain.RoleOwner)
	ny := s.user(t, s.org(t, "New York", "America/New_York"), "ny@example.com", domain.RoleOwner)
	cIst, cNY := s.customer(t, ist, "Aras"), s.customer(t, ny, "Aras")
	if l := s.closed(t, ist, ""); l.Quarter != "2027-Q1" || !slices.Equal(l.Quarters, []string{"2027-Q1"}) || len(l.Quotes) != 0 || l.WinRate != nil || s.list(t, ist).HasClosed {
		t.Fatalf("nothing concluded yet: %+v", l)
	}
	closeOne := func(u user, c string, lira int64, fields string) {
		id := s.quote(t, u, c, lira, "2027-12-31")
		s.change(t, u, id, "send", "")
		s.change(t, u, id, pathOf(fields), fields)
	}
	// 31 December, 23:30 UTC
	closeOne(ist, cIst, 10, won)
	closeOne(ny, cNY, 10, won)
	if l := s.closed(t, ny, ""); l.Quarter != "2026-Q4" || len(l.Quotes) != 1 || l.Quotes[0].ClosedOn != "2026-12-31" {
		t.Errorf("New York: %+v", l)
	}
	if l := s.closed(t, ist, "2027-Q1"); len(l.Quotes) != 1 || l.Quotes[0].ClosedOn != "2027-01-01" {
		t.Errorf("Istanbul: %+v", l)
	}
	if l := s.closed(t, ist, "2026-Q4"); len(l.Quotes) != 0 {
		t.Errorf("Istanbul's last quarter: %+v", l)
	}
	s.clock.Advance(24 * time.Hour)
	closeOne(ist, cIst, 30, lostPrice)
	s.clock.Advance(time.Hour)
	closeOne(ist, cIst, 5, abandoned)
	s.clock.Advance(200 * 24 * time.Hour) // July
	closeOne(ist, cIst, 7, won)

	l := s.closed(t, ist, "")
	if l.Quarter != "2027-Q3" || !slices.Equal(l.Quarters, []string{"2027-Q3", "2027-Q2", "2027-Q1"}) || l.numbers() != "TKF-2027-004" {
		t.Errorf("the present quarter: %+v", l)
	}
	l = s.closed(t, ist, "2027-Q1")
	if l.numbers() != "TKF-2027-003 TKF-2027-002 TKF-2027-001" {
		t.Errorf("the last concluded first: %s", l.numbers())
	}
	sums := map[string][2]int64{}
	for _, q := range l.Quotes {
		sums[q.Outcome] = [2]int64{sums[q.Outcome][0] + q.Amount, sums[q.Outcome][1] + 1}
	}
	for outcome, got := range map[string][2]int64{"won": {l.Won.Total, int64(l.Won.Count)}, "lost": {l.Lost.Total, int64(l.Lost.Count)}, "abandoned": {l.Abandoned.Total, int64(l.Abandoned.Count)}} {
		if got != sums[outcome] {
			t.Errorf("%s: %v, the rows give %v", outcome, got, sums[outcome])
		}
	}
	if l.WinRate == nil || l.WinRate.ByCount != 50 || l.WinRate.ByAmount != 25 {
		t.Errorf("rate: %+v", l.WinRate)
	}
	if a := s.get(t, ist, quotesPath+"/closed?quarter=2027-Q5"); a.code != http.StatusBadRequest {
		t.Errorf("%d %s", a.code, a.body)
	}
}

// AC-11, AC-12, AC-15
func TestIntegrationLifecycleRoles(t *testing.T) {
	s := start(t)
	org := s.org(t, "Acme", "")
	users := map[domain.Role]user{}
	for _, r := range domain.Roles {
		users[r] = s.user(t, org, string(r)+"@example.com", r)
	}
	owner, sales, finance, viewer := users[domain.RoleOwner], users[domain.RoleSales], users[domain.RoleFinance], users[domain.RoleViewer]
	c := s.customer(t, owner, "Gizli Müşteri")
	owners := s.quote(t, owner, c, 100, "2027-01-31")
	s.change(t, owner, owners, "send", "")
	s.change(t, owner, owners, "win", won)

	// a colleague's concluded quote does not show in any way
	if l := s.list(t, sales); l.HasClosed || !s.list(t, owner).HasClosed || !s.list(t, finance).HasClosed {
		t.Errorf("sales is told of a colleague's concluded quote: %+v", l)
	}
	s.clock.Advance(100 * 24 * time.Hour)
	if l := s.closed(t, sales, ""); !slices.Equal(l.Quarters, []string{"2027-Q2"}) {
		t.Errorf("the quarters offered to sales give it away: %v", l.Quarters)
	}
	own := s.quote(t, sales, c, 300, "2027-05-31")
	s.change(t, sales, own, "send", "")
	open := s.quote(t, sales, c, 7, "2027-05-31")
	s.change(t, owner, open, "send", "") // the owner changes any quote
	s.change(t, sales, own, "close", lostPrice)
	for _, u := range []user{owner, finance} {
		if l := s.closed(t, u, "2027-Q1"); l.OwnOnly || l.Won.Count != 1 || len(l.Quarters) != 2 {
			t.Errorf("%s: %+v", u.email, l)
		}
		if l := s.closed(t, u, ""); l.Lost.Count != 1 || l.WinRate.ByCount != 0 {
			t.Errorf("%s: %+v", u.email, l)
		}
		if d := s.detail(t, u, own); d.Responsible != "Ad sales@example.com" {
			t.Errorf("%s: %+v", u.email, d)
		}
	}
	if l := s.closed(t, sales, ""); !l.OwnOnly || l.numbers() != "TKF-2027-002" || l.Won.Count != 0 || l.WinRate.ByCount != 0 {
		t.Errorf("sales: %+v", l)
	}
	if l := s.closed(t, sales, "2027-Q1"); len(l.Quotes) != 0 || l.WinRate != nil {
		t.Errorf("sales sees the owner's: %+v", l)
	}

	if d := s.detail(t, finance, open); d.Actions.Send || d.Actions.Revise || len(d.Actions.Outcomes) != 0 {
		t.Errorf("finance is offered %+v", d.Actions)
	}
	if d := s.detail(t, sales, open); d.Actions.Send || !d.Actions.Revise || len(d.Actions.Outcomes) != 3 {
		t.Errorf("sales is offered %+v", d.Actions)
	}
	// the owner alone may undo a win, a colleague's as well as their own
	mine := s.quote(t, sales, c, 9, "2027-05-31")
	s.change(t, sales, mine, "send", "")
	s.change(t, sales, mine, "win", won)
	for _, u := range []user{owner, sales, finance} {
		if got := s.detail(t, u, mine).Actions.UndoWin; got != (u == owner) {
			t.Errorf("%s is offered to undo a win: %v", u.email, got)
		}
	}
	if s.detail(t, owner, own).Actions.UndoWin || s.detail(t, owner, open).Actions.UndoWin {
		t.Error("only a win can be undone")
	}
	if a := s.send(t, sales, http.MethodPost, quotesPath+"/"+mine+"/undo-win", s.newKey(), body(2, `"job":null,"reason":"yanlış"`)); a.code != http.StatusForbidden {
		t.Errorf("sales undoes a win: %d %s", a.code, a.body)
	}
	before := s.detail(t, owner, open)
	events := s.count(t, `select count(*) from event_log`)
	for _, u := range []user{finance, viewer} {
		for _, op := range append(slices.Clone(operations), struct{ name, path, fields string }{"undo", "undo-win", `"job":null,"reason":"yanlış"`}) {
			a := s.send(t, u, http.MethodPost, quotesPath+"/"+open+"/"+op.path, s.newKey(), body(before.Version, op.fields))
			if a.code != http.StatusForbidden || strings.Contains(a.body, "Gizli") || strings.Contains(a.body, "TKF") {
				t.Errorf("%s, %s: %d %s", u.email, op.name, a.code, a.body)
			}
		}
	}
	for _, path := range []string{quotesPath + "/" + open, quotesPath + "/closed", quotesPath + "/closed?quarter=2027-Q1"} {
		if a := s.get(t, viewer, path); a.code != http.StatusForbidden || strings.Contains(a.body, "Gizli") || strings.Contains(a.body, "TKF") || strings.Contains(a.body, "rate") {
			t.Errorf("viewer, %s: %d %s", path, a.code, a.body)
		}
	}
	if after := s.detail(t, owner, open); after.Version != before.Version || after.Status != before.Status || s.count(t, `select count(*) from event_log`) != events {
		t.Errorf("a refused role changed something: %+v", after)
	}
}

// AC-13, AC-14, AC-21: another organization's quote, a colleague's, and none at all answer alike.
func TestIntegrationUnseenQuoteAnswersAsMissing(t *testing.T) {
	s := start(t)
	a, b := s.org(t, "Alfa", ""), s.org(t, "Beta", "")
	owner, sales := s.user(t, a, "o@example.com", domain.RoleOwner), s.user(t, a, "s@example.com", domain.RoleSales)
	stranger := s.user(t, b, "b@example.com", domain.RoleOwner)
	colleagues := s.quote(t, owner, s.customer(t, owner, "A"), 1, "2027-01-31")
	foreign := s.quote(t, stranger, s.customer(t, stranger, "B"), 1, "2027-01-31")
	missing := s.newKey()
	requests := []struct{ method, path, body string }{{http.MethodGet, "", ""}, {http.MethodPost, "/send", body(0, "")},
		{http.MethodPost, "/revisions", body(0, revise450)}, {http.MethodPost, "/close", body(0, abandoned)}}
	for _, c := range []struct {
		who user
		id  string
	}{{sales, colleagues}, {sales, foreign}, {owner, foreign}} {
		for _, r := range requests {
			unseen := s.send(t, c.who, r.method, quotesPath+"/"+c.id+r.path, s.newKey(), r.body)
			none := s.send(t, c.who, r.method, quotesPath+"/"+missing+r.path, s.newKey(), r.body)
			if unseen != none || none.code != http.StatusNotFound {
				t.Errorf("%s %s: unseen %+v, missing %+v", r.method, r.path, unseen, none)
			}
		}
		event := `select count(*) from event_log where kind = 'unknown_quote_ref' and subject = $1 and actor_id = $2 and tenant_id = $3 and occurred_at = $4`
		if n := s.count(t, event, c.id, c.who.id, a, newYear); n != len(requests) {
			t.Errorf("%s: %d events, want one for each request", c.who.email, n)
		}
	}
	if n := s.count(t, `select count(*) from event_log where kind = 'unknown_quote_ref' and subject = $1`, missing); n != 3*len(requests) {
		t.Errorf("a missing quote gets the same event: %d", n)
	}
	if res := s.get(t, sales, quotesPath+"/not-an-id"); res.code != http.StatusNotFound || s.count(t, `select count(*) from event_log where subject = 'not-an-id'`) != 0 {
		t.Errorf("a malformed id: %d", res.code)
	}
	if n := s.count(t, `select count(*) from quotes where version <> 0 or status <> 'draft'`) + s.count(t, `select count(*) from quote_changes`) + s.count(t, `select count(*) from quote_revisions where rev > 0`); n != 0 {
		t.Errorf("%d rows changed", n)
	}
}

// AC-16
func TestIntegrationLifecycleNeverCrossesTenants(t *testing.T) {
	s := start(t)
	ua := s.user(t, s.org(t, "Alfa", ""), "a@example.com", domain.RoleOwner)
	ub := s.user(t, s.org(t, "Beta", ""), "b@example.com", domain.RoleOwner)
	ca, cb := s.customer(t, ua, "A"), s.customer(t, ub, "B")
	s.quote(t, ub, cb, 5, "2027-12-31")
	seen := func(u user) string {
		return s.get(t, u, quotesPath).body + s.get(t, u, quotesPath+"/closed").body + s.get(t, u, quotesPath+"/closed?quarter=2027-Q1").body + s.openHero(t, u)
	}
	first := seen(ub)
	for _, fields := range []string{won, lostPrice, abandoned} {
		id := s.quote(t, ua, ca, 1_000, "2027-01-31")
		s.change(t, ua, id, "send", "")
		s.change(t, ua, id, pathOf(fields), fields)
	}
	if got := seen(ub); got != first {
		t.Errorf("A's work shows in B:\n%s\n%s", first, got)
	}
	s.clock.Advance(100 * 24 * time.Hour) // B's first quarter with a conclusion must not be A's
	id := s.quote(t, ub, cb, 9, "2027-12-31")
	s.change(t, ub, id, "send", "")
	s.change(t, ub, id, "win", won)
	if l := s.closed(t, ub, ""); len(l.Quarters) != 1 || l.Won.Total != 900 || l.WinRate.ByCount != 100 {
		t.Errorf("B: %+v", l)
	}
	if l := s.closed(t, ua, ""); len(l.Quotes) != 0 || l.WinRate != nil || len(l.Quarters) != 2 {
		t.Errorf("A: %+v", l)
	}
	if l := s.closed(t, ua, "2027-Q1"); l.WinRate == nil || l.WinRate.ByCount != 50 || l.Won.Count+l.Lost.Count+l.Abandoned.Count != 3 {
		t.Errorf("A's first quarter: %+v", l)
	}
}

// AC-17
func TestIntegrationConcurrentChangesOneWins(t *testing.T) {
	s, u, c := acme(t)
	colleague := s.user(t, u.org, "c@example.com", domain.RoleOwner)
	for round := range 3 {
		id := s.quote(t, u, c, 1, "2027-01-31")
		s.change(t, u, id, "send", "")
		allowed := []struct{ path, fields string }{{"revisions", revise450}, {"win", won}, {"close", lostPrice}, {"close", abandoned}}
		stored := 0
		for i, a := range s.together(t, 8, func(i int) (answer, error) {
			op := allowed[i%4]
			return s.request(t.Context(), []user{u, colleague}[i%2], http.MethodPost, quotesPath+"/"+id+"/"+op.path,
				fmt.Sprintf("40000000-0000-4000-%d000-%012d", 8+round%2, round*100+i), body(1, op.fields), nil)
		}) {
			if a.code == http.StatusOK {
				stored++
			} else if a.code != http.StatusConflict || !strings.Contains(a.body, "quote-changed") {
				t.Errorf("request %d: %d %s", i, a.code, a.body)
			}
		}
		if n := s.count(t, `select count(*) from quote_changes where quote_id = $1`, id); stored != 1 || n != 2 || s.count(t, `select version from quotes where id = $1`, id) != 2 {
			t.Errorf("%d answers say stored, %d changes", stored, n)
		}
	}
	// a screen that shows an old version changes nothing, also when the state is the same again
	id := s.quote(t, u, c, 1, "2027-01-31")
	s.change(t, u, id, "send", "")
	s.change(t, u, id, "revisions", revise450)
	s.change(t, u, id, "send", "")
	before := s.get(t, u, quotesPath+"/"+id).body
	for _, op := range operations {
		if a := s.send(t, u, http.MethodPost, quotesPath+"/"+id+"/"+op.path, s.newKey(), body(1, op.fields)); a.code != http.StatusConflict || !strings.Contains(a.body, "quote-changed") {
			t.Errorf("%s on an old version: %d %s", op.name, a.code, a.body)
		}
	}
	if s.get(t, u, quotesPath+"/"+id).body != before {
		t.Error("an old version changed the quote")
	}
}

// AC-18
func TestIntegrationRetryIsOneChange(t *testing.T) {
	s, u, c := acme(t)
	id := s.quote(t, u, c, 1, "2027-01-31")
	path := quotesPath + "/" + id
	for i, op := range []struct{ path, fields, operation string }{{"/send", "", "send"}, {"/revisions", revise450, "revise"}, {"/close", lostPrice, "lost"}} {
		key := s.newKey()
		request := func(int) (answer, error) {
			return s.request(t.Context(), u, http.MethodPost, path+op.path, key, body(i, op.fields), nil)
		}
		answers := s.together(t, 8, request)
		again, err := request(0)
		if err != nil {
			t.Fatal(err)
		}
		for _, a := range append(answers, again) {
			var got changed
			a.json(t, &got)
			if a.code != http.StatusOK || got.Change.Operation != op.operation || got.Quote.Version != i+1 {
				t.Errorf("%s: %d %s", op.path, a.code, a.body)
			}
		}
		if n, e := s.count(t, `select count(*) from quote_changes`), s.count(t, `select count(*) from event_log where kind like 'quote\_%' and kind <> 'quote_opened'`); n != i+1 || e != i+1 {
			t.Errorf("after %s: %d changes, %d events", op.path, n, e)
		}
	}
	if n := s.count(t, `select count(*) from quote_revisions`); n != 2 {
		t.Errorf("%d revisions", n)
	}

	// another change came between: the repeat is still a success, and names its own revision
	id = s.quote(t, u, c, 1, "2027-01-31")
	path = quotesPath + "/" + id + "/revisions"
	key := s.newKey()
	s.send(t, u, http.MethodPost, path, key, body(0, revise450))
	s.change(t, u, id, "revisions", revise450)
	var got changed
	a := s.send(t, u, http.MethodPost, path, key, body(0, revise450))
	a.json(t, &got)
	if a.code != http.StatusOK || got.Change.Rev != 1 || got.Quote.Rev != 2 {
		t.Errorf("%d %s", a.code, a.body)
	}
	for name, other := range map[string]string{"another amount": strings.Replace(body(0, revise450), "45000000", "45000100", 1), "another version": body(2, revise450)} {
		if a := s.send(t, u, http.MethodPost, path, key, other); a.code != http.StatusConflict || !strings.Contains(a.body, "quote-changed") {
			t.Errorf("the key with %s: %d %s", name, a.code, a.body)
		}
	}
	if n := s.count(t, `select count(*) from quote_revisions where quote_id = $1`, id); n != 3 {
		t.Errorf("%d revisions", n)
	}
}

// AC-18, 0005/AC-13: the retry of an opening is compared with what was opened, not with a later revision.
func TestIntegrationOpenRetryAfterRevision(t *testing.T) {
	s, u, c := acme(t)
	key, opening := s.newKey(), quoteBody(c, "Depo", 395_000, "2027-01-31")
	first := s.send(t, u, http.MethodPost, quotesPath, key, opening)
	id := s.list(t, u).Quotes[0].ID
	s.change(t, u, id, "revisions", revise450)
	if again := s.send(t, u, http.MethodPost, quotesPath, key, opening); again.code != http.StatusOK || again.body != first.body {
		t.Errorf("%d %s", again.code, again.body)
	}
	if a := s.send(t, u, http.MethodPost, quotesPath, key, quoteBody(c, "Depo", 450_000, "2027-02-28")); a.code != http.StatusConflict {
		t.Errorf("the revision's content is not what was opened: %d %s", a.code, a.body)
	}
}

// AC-19
func TestIntegrationLifecycleEvents(t *testing.T) {
	s, u, c := acme(t)
	id := s.quote(t, u, c, 1, "2027-01-31")
	s.clock.Advance(time.Hour)
	s.change(t, u, id, "send", "")
	s.change(t, u, id, "revisions", revise450)
	s.change(t, u, id, "send", "")
	s.change(t, u, id, "win", won)
	rows, err := s.admin.Query(t.Context(), `select kind || ' ' || subject from event_log
		where kind <> 'quote_opened' and actor_id = $1 and tenant_id = $2 and occurred_at = $3 order by subject`, u.id, u.org, newYear.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for rows.Next() {
		var e string
		if err := rows.Scan(&e); err != nil {
			t.Fatal(err)
		}
		got = append(got, e)
	}
	want := []string{"quote_sent TKF-2027-001 R0 draft>sent", "quote_revised TKF-2027-001 R1 sent>revising", "quote_closed TKF-2027-001 R1 sent>won", "job_opened İŞ-001 TKF-2027-001 R1", "quote_sent TKF-2027-001 R1 revising>sent"}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}

	// no event, no change
	id = s.quote(t, u, c, 1, "2027-01-31")
	s.exec(t, `revoke insert on event_log from scorecard_app`)
	for _, op := range []struct{ path, fields string }{{"send", ""}, {"revisions", revise450}, {"close", abandoned}} {
		if a := s.send(t, u, http.MethodPost, quotesPath+"/"+id+"/"+op.path, s.newKey(), body(0, op.fields)); a.code != http.StatusInternalServerError {
			t.Errorf("%s: %d %s", op.path, a.code, a.body)
		}
	}
	if d := s.detail(t, u, id); d.Version != 0 || d.Status != "draft" || len(d.Revisions) != 1 || s.count(t, `select count(*) from quote_changes where quote_id = $1`, id) != 0 {
		t.Errorf("a change without its event stayed: %+v", d)
	}
}

// AC-20
func TestIntegrationLifecycleLogsHoldNoAmountsOrNotes(t *testing.T) {
	s, u, c := acme(t)
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(s.logs, nil))) // the request log line
	t.Cleanup(func() { slog.SetDefault(old) })
	revision := `"amount_kurus":765432100,"valid_until":"2027-02-28","note":"gizli revizyon notu"`
	closing := `"outcome":"lost","reason":"other","note":"gizli sonuç notu"`
	id := s.quote(t, u, c, 7_654_321, "2027-01-31")
	s.change(t, u, id, "send", "")
	s.change(t, u, id, "revisions", revision)
	s.change(t, u, id, "close", closing)
	for _, r := range [][2]string{{"revisions", body(0, revision)}, {"close", body(3, closing)}, {"revisions", strings.Replace(body(3, revision), "2027-02-28", "2020-01-01", 1)}} { // refused
		if a := s.send(t, u, http.MethodPost, quotesPath+"/"+id+"/"+r[0], s.newKey(), r[1]); a.code != http.StatusConflict {
			t.Fatalf("%d %s", a.code, a.body)
		}
	}
	// failures while the values are being written
	id = s.quote(t, u, c, 7_654_321, "2027-01-31")
	s.change(t, u, id, "send", "")
	s.exec(t, `revoke insert on quote_revisions from scorecard_app`)
	fail := func(path, fields, canary string) {
		t.Helper()
		if a := s.send(t, u, http.MethodPost, quotesPath+"/"+id+"/"+path, s.newKey(), body(1, fields)); a.code != http.StatusInternalServerError || strings.Contains(a.body, "gizli") {
			t.Fatalf("%s: %d %s", path, a.code, a.body)
		}
		if !strings.Contains(s.logs.String(), canary) {
			t.Fatalf("the failed write was not captured: %s", s.logs)
		}
	}
	fail("revisions", revision, "quotes: revision")
	// a check that refuses the row: PostgreSQL's own message would quote the whole row in its detail
	s.exec(t, `alter table quote_changes add constraint broken check (note is null) not valid`)
	fail("close", closing, `constraint \"broken\"`)

	logs := s.logs.String()
	if !strings.Contains(logs, "POST /api/v1/quotes/{id}/close") || strings.Contains(logs, id) {
		t.Errorf("the request line names the route, not the quote: %s", logs)
	}
	var events string
	if err := s.admin.QueryRow(t.Context(), `select string_agg(e::text, ' ') from event_log e`).Scan(&events); err != nil || !strings.Contains(events, "quote_closed") {
		t.Fatalf("events: %s, %v", events, err)
	}
	for _, secret := range []string{"gizli", "7654321", "7.654.321"} {
		if strings.Contains(logs, secret) || strings.Contains(events, secret) {
			t.Errorf("%q was logged", secret)
		}
	}
}

// AC-22
func TestIntegrationQuoteDetail(t *testing.T) {
	s, u, c := acme(t)
	author := s.user(t, u.org, "a@example.com", domain.RoleOwner)
	id := s.quote(t, u, c, 395_000, "2027-01-31")
	// a quote of the time before the life cycle: nothing has happened to it
	d := s.detail(t, u, id)
	if d.Number != "TKF-2027-001" || d.Title != "Depo" || d.Customer != "Aras" || d.Status != "draft" || d.Version != 0 || d.Rev != 0 || d.Amount != 39_500_000 || *d.DaysLeft != 30 ||
		d.Responsible != "Ad o@example.com" || d.OpenedOn != "2027-01-01" || d.StatusSince != "2027-01-01" || len(d.Revisions) != 1 || d.Revisions[0].Note != nil || d.Closing != nil {
		t.Fatalf("%+v", d)
	}
	day := func(change func()) { s.clock.Advance(24 * time.Hour); change() }
	day(func() { s.change(t, u, id, "send", "") })                  // the 2nd
	day(func() { s.change(t, author, id, "revisions", revise450) }) // the 3rd
	day(func() { s.change(t, u, id, "revisions", revise450) })      // the 4th
	d = s.detail(t, u, id)
	if d.StatusSince != "2027-01-03" || d.OpenedOn != "2027-01-01" {
		t.Errorf("a revision of a quote being revised already does not move the date of its state: %+v", d)
	}
	var chain []string
	for _, r := range d.Revisions {
		chain = append(chain, fmt.Sprintf("R%d %s %s", r.Rev, r.Author, r.AddedOn))
	}
	if want := []string{"R2 Ad o@example.com 2027-01-04", "R1 Ad a@example.com 2027-01-03", "R0 Ad o@example.com 2027-01-01"}; !slices.Equal(chain, want) {
		t.Errorf("%v", chain)
	}
	s.exec(t, `update users set disabled_at = now() where id = $1`, author.id)
	day(func() { s.change(t, u, id, "close", lostPrice) })
	d = s.detail(t, u, id)
	if d.Revisions[1].Author != "Ad a@example.com" {
		t.Errorf("a disabled colleague keeps the name: %+v", d.Revisions[1])
	}
	if d.Closing == nil || d.Closing.Outcome != "lost" || d.Closing.On != "2027-01-05" || *d.Closing.Reason != "price" || d.Closing.Note != nil || d.Closing.By != "Ad o@example.com" ||
		d.DaysLeft != nil || d.StatusSince != "2027-01-05" || d.Actions.Send || d.Actions.Revise || len(d.Actions.Outcomes) != 0 {
		t.Errorf("%+v %+v", d, d.Closing)
	}
}
