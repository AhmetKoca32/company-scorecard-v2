//go:build integration

package integration_test

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/AhmetKoca32/company-scorecard-v2/internal/identity/domain"
)

type openList struct {
	Total  int64 `json:"total_kurus"`
	Count  int
	Expiry []struct {
		Total int64 `json:"total_kurus"`
	}
	Quotes []struct{ ID, Number, Status string }
}

type closedList struct {
	Quarters []string
	Won      struct {
		Total int64 `json:"total_kurus"`
		Count int
	}
	WinRate *struct {
		ByCount int `json:"by_count"`
	} `json:"win_rate"`
	Quotes []struct{ Number, Outcome string }
}

func (s *stack) closed(t *testing.T, u user, quarter string) closedList {
	t.Helper()
	return read[closedList](t, s, u, quotesPath+"/closed?quarter="+quarter)
}

// undoBody is what the screen of a won quote sends: the version, the job it shows and the reason.
func undoBody(d quoteDetail, reason string) string {
	job := "null"
	if d.Job != nil {
		job = fmt.Sprintf(`{"id":"%s","version":%d}`, d.Job.ID, d.Job.Version)
	}
	return body(d.Version, fmt.Sprintf(`"job":%s,"reason":"%s"`, job, reason))
}

func (s *stack) undo(t *testing.T, u user, quote string) done {
	t.Helper()
	return s.do(t, u, quotesPath+"/"+quote+"/undo-win", undoBody(s.quoteOf(t, u, quote), "yanlış teklif"))
}

// AC-13, AC-15
func TestIntegrationUndoWin(t *testing.T) {
	s, u, c := acme(t)
	early, _ := s.won(t, u, c, "Eski çeyrek", 5, single)
	s.clock.Advance(100 * 24 * time.Hour) // April
	plan := `"plan":{"template":"single","start":"2027-04"}`
	q, job := s.won(t, u, c, "Depo", 100, plan)
	for range 5 {
		s.won(t, u, c, "Diğer", 1, plan)
	}
	for range 2 {
		s.do(t, u, quotesPath+"/"+s.sent(t, u, c, "Kayıp", 1)+"/close", body(1, `"outcome":"lost","reason":"price"`))
	}
	if l := s.closed(t, u, ""); l.Won.Count != 6 || l.WinRate == nil || l.WinRate.ByCount != 75 {
		t.Fatalf("%+v", l)
	}
	d := s.quoteOf(t, u, q)
	path := quotesPath + "/" + q + "/undo-win"

	before := s.everything(t)
	for _, reason := range []string{"", "   ", strings.Repeat("ş", 501)} {
		s.refused(t, u, path, undoBody(d, reason), http.StatusUnprocessableEntity, `"field":"reason"`)
	}
	s.refused(t, u, path, body(d.Version, `"reason":"x"`), http.StatusBadRequest, "job is required")
	s.refused(t, u, path, body(d.Version, `"job":{"id":"`+job+`"},"reason":"x"`), http.StatusBadRequest, "job is required")
	// the quote or the job cannot be written: neither changes
	for _, table := range []string{"quote_changes", "job_changes", "event_log"} {
		s.exec(t, `revoke insert on `+table+` from scorecard_app`)
		s.refused(t, u, path, undoBody(d, "x"), http.StatusInternalServerError, "")
		s.exec(t, `grant insert on `+table+` to scorecard_app`)
		s.unchanged(t, before, "an undoing that could not write "+table)
	}

	got := s.do(t, u, path, undoBody(d, " yanlış\\nteklif "))
	if got.Quote == nil || got.Quote.Number != d.Number || got.Job == nil || got.Job.Number != "İŞ-002" {
		t.Errorf("%+v", got)
	}
	after := s.quoteOf(t, u, q)
	if after.Status != "sent" || after.Version != d.Version+1 || after.Amount != 10_000 || after.Job != nil || after.Undone == nil ||
		after.Undone.On != "2027-04-11" || after.Undone.By != "Ad o@example.com" || after.Undone.Reason != "yanlış teklif" || after.Actions.UndoWin || after.Actions.OpenJob {
		t.Errorf("%+v %+v", after, after.Undone)
	}
	if j := s.job(t, u, job); j.Status != "cancelled" || j.Cancelled == nil || j.Cancelled.Reason != "yanlış teklif" || j.Cancelled.On != "2027-04-11" {
		t.Errorf("%+v", j)
	}
	// it is open again in the list, in the total, in the chart and on the scorecard
	l := read[openList](t, s, u, quotesPath)
	var chart int64
	for _, g := range l.Expiry {
		chart += g.Total
	}
	if l.Count != 1 || l.Total != 10_000 || chart != 10_000 || l.Quotes[0].ID != q || l.Quotes[0].Status != "sent" || !strings.Contains(s.get(t, u, cardPath).body, `"open_quotes":{"total_kurus":10000,"count":1}`) {
		t.Errorf("%+v, scorecard %s", l, s.get(t, u, cardPath).body)
	}
	if l := s.closed(t, u, ""); l.Won.Count != 5 || l.Won.Total != 500 || l.WinRate.ByCount != 71 || len(l.Quotes) != 7 {
		t.Errorf("%+v", l)
	}
	if l := s.jobs(t, u, "cancelled"); l.numbers() != "İŞ-002" {
		t.Errorf("%+v", l)
	}

	// one won in an earlier quarter leaves that quarter, and with it goes the quarter's only conclusion
	if l := s.closed(t, u, "2027-Q1"); l.Won.Count != 1 || !slices.Equal(l.Quarters, []string{"2027-Q2", "2027-Q1"}) {
		t.Fatalf("%+v", l)
	}
	s.do(t, u, quotesPath+"/"+early+"/undo-win", undoBody(s.quoteOf(t, u, early), strings.Repeat("ş", 500)))
	if l := s.closed(t, u, "2027-Q1"); l.Won.Count != 0 || l.WinRate != nil || len(l.Quotes) != 0 {
		t.Errorf("%+v", l)
	}
}

// AC-14
func TestIntegrationUndoThenWinAgain(t *testing.T) {
	s, u, c := acme(t)
	q, first := s.won(t, u, c, "Depo", 100, single)
	path := quotesPath + "/" + q
	key, request := s.newKey(), undoBody(s.quoteOf(t, u, q), "yanlış")
	if a := s.send(t, u, http.MethodPost, path+"/undo-win", key, request); a.code != http.StatusOK {
		t.Fatalf("%d %s", a.code, a.body)
	}
	again := s.do(t, u, path+"/win", body(3, installments("2027-01", 2)))
	if again.Job.Number != "İŞ-002" {
		t.Errorf("%+v", again.Job)
	}
	// the first undoing comes again, late: it is a success, and the new job is none of its business
	before := s.everything(t)
	var got done
	a := s.send(t, u, http.MethodPost, path+"/undo-win", key, request)
	a.json(t, &got)
	if a.code != http.StatusOK || got.Job == nil || got.Job.ID != first {
		t.Errorf("%d %s", a.code, a.body)
	}
	s.unchanged(t, before, "a repeated undoing")
	if d := s.quoteOf(t, u, q); d.Status != "won" || d.Undone != nil || d.Job == nil || d.Job.ID != again.Job.ID {
		t.Errorf("%+v", d)
	}
	if s.job(t, u, first).Status != "cancelled" {
		t.Error("the old job came back")
	}
	if l := s.closed(t, u, ""); l.Won.Count != 1 || len(l.Quotes) != 1 || l.Won.Total != 10_000 || l.WinRate.ByCount != 100 {
		t.Errorf("a quote won twice counts once: %+v", l)
	}
	// undone again, it takes every other change of a sent quote
	s.undo(t, u, q)
	s.do(t, u, path+"/revisions", body(5, `"amount_kurus":20000,"valid_until":"2027-12-31","note":"x"`))
	s.do(t, u, path+"/close", body(6, `"outcome":"lost","reason":"price"`))
	if l := s.closed(t, u, ""); l.Won.Count != 0 || len(l.Quotes) != 1 || l.WinRate.ByCount != 0 {
		t.Errorf("%+v", l)
	}
	// a win without a job is undone too
	old := s.sent(t, u, c, "Eski", 5)
	s.wonBefore(t, u, old)
	if got := s.undo(t, u, old); got.Job != nil || s.quoteOf(t, u, old).Status != "sent" {
		t.Errorf("%+v", got)
	}
}

// AC-14
func TestIntegrationUndoRefused(t *testing.T) {
	s, u, c := acme(t)
	for _, close := range []string{`"outcome":"lost","reason":"price"`, `"outcome":"abandoned"`, ""} {
		q := s.sent(t, u, c, "Depo", 1)
		if close != "" {
			s.do(t, u, quotesPath+"/"+q+"/close", body(1, close))
		}
		before := s.everything(t)
		s.refused(t, u, quotesPath+"/"+q+"/undo-win", undoBody(s.quoteOf(t, u, q), "x"), http.StatusConflict, "transition-not-allowed")
		s.unchanged(t, before, "an undoing of what was not won")
	}
}

// AC-21
func TestIntegrationConcurrentJobChanges(t *testing.T) {
	s, u, c := acme(t)
	colleague := s.user(t, u.org, "c@example.com", domain.RoleOwner)
	both := []user{u, colleague}
	keys := make([]string, 8)
	fresh := func() {
		for i := range keys {
			keys[i] = s.newKey()
		}
	}
	type command struct{ path, body string }
	// race sends the commands at once, several times each, and gives the one that was stored.
	race := func(name string, commands ...command) int {
		t.Helper()
		fresh()
		stored, count := -1, 0
		for i, a := range s.together(t, len(keys), func(i int) (answer, error) {
			x := commands[i%len(commands)]
			return s.request(t.Context(), both[i/len(commands)%2], http.MethodPost, x.path, keys[i], x.body, nil)
		}) {
			switch {
			case a.code/100 == 2:
				stored = i % len(commands)
				count++
			case a.code != http.StatusConflict || !strings.Contains(a.body, "-changed"):
				t.Errorf("%s, request %d: %d %s", name, i, a.code, a.body)
			}
		}
		if count != 1 {
			t.Errorf("%s: %d stored", name, count)
		}
		return stored
	}
	active := func(quote string) int {
		return s.count(t, `select count(*) from jobs where quote_id = $1 and status = 'active'`, quote)
	}
	for range 3 {
		// two plans, and a cancellation
		id := s.direct(t, u, c, "x", 100, single)
		race("plans", command{jobsPath + "/" + id + "/plan", body(0, installments("2027-01", 2))}, command{jobsPath + "/" + id + "/plan", body(0, installments("2027-01", 3))},
			command{jobsPath + "/" + id + "/cancel", body(0, `"reason":"x"`)})
		if n := s.count(t, `select count(*) from job_changes where job_id = $1`, id); n != 1 || s.count(t, `select version from jobs where id = $1`, id) != 1 {
			t.Errorf("%d changes stored", n)
		}

		// two wins with different plans
		q := s.sent(t, u, c, "x", 100)
		race("wins", command{quotesPath + "/" + q + "/win", body(1, single)}, command{quotesPath + "/" + q + "/win", body(1, installments("2027-01", 2))})
		if active(q) != 1 {
			t.Errorf("%d jobs", active(q))
		}

		// a job opened while the win is undone
		q = s.sent(t, u, c, "x", 100)
		s.wonBefore(t, u, q)
		open, undo := command{quotesPath + "/" + q + "/job", body(2, single)}, command{quotesPath + "/" + q + "/undo-win", body(2, `"job":null,"reason":"x"`)}
		if won := race("open and undo", open, undo); active(q) != 1-won || (s.quoteOf(t, u, q).Status == "won") != (won == 0) {
			t.Errorf("a quote and its job disagree: %d stored, %d active", won, active(q))
		}

		// a plan changed while the win is undone
		q, job := s.won(t, u, c, "x", 100, single)
		undo = command{quotesPath + "/" + q + "/undo-win", undoBody(s.quoteOf(t, u, q), "x")}
		if won := race("replan and undo", command{jobsPath + "/" + job + "/plan", body(0, installments("2027-01", 2))}, undo); active(q) != 1-won || (s.quoteOf(t, u, q).Status == "won") != (won == 0) {
			t.Errorf("a quote and its job disagree: %d stored, %d active", won, active(q))
		}
	}

	// the same pairs one after the other, from two screens that both show what was there before
	stale := func(first, second command) {
		t.Helper()
		s.do(t, u, first.path, first.body)
		before := s.everything(t)
		s.refused(t, colleague, second.path, second.body, http.StatusConflict, "-changed")
		s.unchanged(t, before, "a command from an old screen")
	}
	pair := func(reversed bool) {
		order := func(a, b command) {
			t.Helper()
			if reversed {
				a, b = b, a
			}
			stale(a, b)
		}
		q := s.sent(t, u, c, "x", 100)
		s.wonBefore(t, u, q)
		order(command{quotesPath + "/" + q + "/job", body(2, single)}, command{quotesPath + "/" + q + "/undo-win", body(2, `"job":null,"reason":"x"`)})
		q, job := s.won(t, u, c, "x", 100, single)
		order(command{jobsPath + "/" + job + "/plan", body(0, installments("2027-01", 2))}, command{quotesPath + "/" + q + "/undo-win", undoBody(s.quoteOf(t, u, q), "x")})
	}
	pair(false)
	pair(true)

	// jobs opened at once each get a number of their own
	last := s.count(t, `select last_seq from job_counters`)
	fresh()
	var numbers, want []string
	for i, a := range s.together(t, len(keys), func(i int) (answer, error) {
		return s.request(t.Context(), both[i%2], http.MethodPost, jobsPath, keys[i], directBody(c, "x", 1, single), nil)
	}) {
		var d done
		a.json(t, &d)
		numbers, want = append(numbers, d.Job.Number), append(want, fmt.Sprintf("İŞ-%03d", last+1+i))
	}
	slices.Sort(numbers)
	if !slices.Equal(numbers, want) {
		t.Errorf("%v, want %v", numbers, want)
	}
}

// AC-22: each of the six commands, sent eight times at once and once more later, is one record.
func TestIntegrationJobRetryIsOneRecord(t *testing.T) {
	s, u, c := acme(t)
	q := s.sent(t, u, c, "Kazanılan", 100)
	old := s.sent(t, u, c, "Eski", 100)
	s.wonBefore(t, u, old)
	job := s.direct(t, u, c, "Doğrudan", 100, single)
	won, wonJob := s.won(t, u, c, "Geri alınan", 100, single)
	for _, r := range []struct {
		name, path, body, other, slug string
		grows                         [4]int // jobs, plans, changes of jobs, events
	}{
		{"win", quotesPath + "/" + q + "/win", body(1, single), body(1, installments("2027-01", 2)), "quote-changed", [4]int{1, 1, 0, 2}},
		{"open", quotesPath + "/" + old + "/job", body(2, single), body(2, installments("2027-01", 2)), "quote-changed", [4]int{1, 1, 0, 1}},
		{"direct", jobsPath, directBody(c, "Yeni", 5, single), directBody(c, "Yeni", 6, single), "already-saved", [4]int{1, 1, 0, 1}},
		{"plan", jobsPath + "/" + job + "/plan", body(0, installments("2027-01", 2)), body(0, installments("2027-01", 3)), "job-changed", [4]int{0, 1, 1, 1}},
		{"cancel", jobsPath + "/" + job + "/cancel", body(1, `"reason":"x"`), body(1, `"reason":"y"`), "job-changed", [4]int{0, 0, 1, 1}},
		{"undo", quotesPath + "/" + won + "/undo-win", body(2, `"job":{"id":"`+wonJob+`","version":0},"reason":"x"`), body(2, `"job":{"id":"`+wonJob+`","version":0},"reason":"y"`), "quote-changed", [4]int{0, 0, 1, 2}},
	} {
		counts := func() (n [4]int) {
			for i, table := range []string{"jobs", "job_plans", "job_changes", "event_log"} {
				n[i] = s.count(t, `select count(*) from `+table)
			}
			return n
		}
		before, key := counts(), s.newKey()
		send := func(int) (answer, error) {
			return s.request(t.Context(), u, http.MethodPost, r.path, key, r.body, nil)
		}
		answers := s.together(t, 8, send)
		s.clock.Advance(40 * 24 * time.Hour) // a month later the retry is not judged by the new month
		late, err := send(0)
		if err != nil {
			t.Fatal(err)
		}
		created := 0
		for _, a := range append(answers, late) {
			if a.code == http.StatusCreated {
				created++
			}
			if a.code/100 != 2 || a.body != late.body {
				t.Errorf("%s: %d %s", r.name, a.code, a.body)
			}
		}
		if want := map[bool]int{true: 1}[r.name == "direct"]; created != want {
			t.Errorf("%s: %d answers say created", r.name, created)
		}
		after := counts()
		for i := range after {
			if after[i]-before[i] != r.grows[i] {
				t.Errorf("%s: %v before, %v after, want %v more", r.name, before, after, r.grows)
				break
			}
		}
		if a := s.send(t, u, http.MethodPost, r.path, key, r.other); a.code != http.StatusConflict || !strings.Contains(a.body, r.slug) {
			t.Errorf("%s, the key with other content: %d %s", r.name, a.code, a.body)
		}
		if a := s.send(t, u, http.MethodPost, r.path, "", r.body); a.code != http.StatusBadRequest {
			t.Errorf("%s without a key: %d %s", r.name, a.code, a.body)
		}
		if counts() != after {
			t.Errorf("%s: a refused repeat wrote something", r.name)
		}
	}
}

// Plan Q-2: a command takes one connection. One that asked for a second inside its transaction would
// wait for itself, with this pool always and with a larger one under load.
func TestIntegrationWinNeedsOneConnection(t *testing.T) {
	s := startWith(t, options{conns: 1})
	u := s.user(t, s.org(t, "Acme", ""), "o@example.com", domain.RoleOwner)
	c := s.customer(t, u, "Aras")
	q, job := s.won(t, u, c, "Depo", 100, single)
	s.do(t, u, jobsPath+"/"+job+"/plan", body(0, installments("2027-01", 2)))
	s.undo(t, u, q)
	s.wonBefore(t, u, q)
	s.do(t, u, quotesPath+"/"+q+"/job", body(4, single))
	s.do(t, u, jobsPath+"/"+s.direct(t, u, c, "x", 1, single)+"/cancel", body(0, `"reason":"x"`))
	s.refused(t, u, quotesPath+"/"+s.newKey()+"/win", body(1, single), http.StatusNotFound, "")
}
