package app

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/AhmetKoca32/company-scorecard-v2/internal/jobs/domain"
)

func thisMonth() PlanFields { return PlanFields{Template: domain.Single, Start: "2027-01"} }

// AC-10 and AC-5: a refused form names every field that is wrong, in the order of the screen, and nothing
// is stored.
func TestJobFieldErrors(t *testing.T) {
	for name, c := range map[string]struct {
		in   DirectInput
		want string
	}{
		"nothing filled in": {DirectInput{}, "customer_id:required title:required amount_kurus:out_of_range plan.template:required"},
		"no customer":       {DirectInput{Title: "Depo", Amount: 100, Plan: thisMonth()}, "customer_id:required"},
		"with kuruş":        {DirectInput{CustomerID: customer, Title: "Depo", Amount: 150, Plan: thisMonth()}, "amount_kurus:invalid"},
		"a month's amount, which is the one entered": {DirectInput{CustomerID: customer, Title: "Depo", Amount: 100, Plan: PlanFields{Template: domain.Monthly, Start: "2027-01", End: "2027-12"}},
			"monthly_amount_kurus:out_of_range"},
		"a product past the limit": {DirectInput{CustomerID: customer, Title: "Depo", Monthly: 9_000_000_000, Plan: PlanFields{Template: domain.Monthly, Start: "2027-01", End: "2027-12"}},
			"monthly_amount_kurus:out_of_range"},
		// December in New York, January in Istanbul: thirteen months back is outside, twelve are not
		"too early": {DirectInput{CustomerID: customer, Title: "Depo", Amount: 100, Plan: PlanFields{Template: domain.Single, Start: "2025-12"}}, "plan.start:out_of_range"},
		"too late":  {DirectInput{CustomerID: customer, Title: "Depo", Amount: 100, Plan: PlanFields{Template: domain.Single, Start: "2029-02"}}, "plan.start:out_of_range"},
		"a title and a line": {DirectInput{CustomerID: customer, Amount: 200, Plan: PlanFields{Template: domain.Manual, Lines: []LineFields{{Month: "2027-01", Amount: 100}, {Month: "2027-01", Amount: 100}}}},
			"title:required plan.lines.1.month:repeated"},
	} {
		s, f := setup(t, domain.RoleOwner)
		c.in.RequestKey = key
		_, err := s.OpenDirect(t.Context(), actor, c.in)
		var v ValidationError
		if !errors.As(err, &v) {
			t.Errorf("%s: %v", name, err)
			continue
		}
		var got []string
		for _, e := range v {
			got = append(got, e.Field+":"+e.Code)
		}
		if strings.Join(got, " ") != c.want || len(f.opened) != 0 {
			t.Errorf("%s: %v, want %s", name, got, c.want)
		}
	}
	s, f := setup(t, domain.RoleOwner)
	for _, start := range []string{"2026-01", "2029-01"} {
		if _, err := s.OpenDirect(t.Context(), actor, DirectInput{CustomerID: customer, Title: "Depo", Amount: 100, Plan: PlanFields{Template: domain.Single, Start: start}, RequestKey: key}); err != nil {
			t.Errorf("%s: %v", start, err)
		}
	}
	if len(f.opened) != 2 || f.opened[0].Plan.Lines[0] != (Line{Month: month(t, "2026-01"), Amount: 100}) {
		t.Errorf("%+v", f.opened)
	}
}

func TestNewServiceNeedsItsParts(t *testing.T) {
	if _, err := NewService(Deps{}); err == nil {
		t.Error("a service without its parts was built")
	}
}

// The role comes before the key, the key before whether the job is there, and all of them before a
// transaction begins.
func TestOrderOfChecks(t *testing.T) {
	change := ChangeInput{JobID: jobID, RequestKey: key}
	seen := SeenQuote{QuoteID: quoteID, Version: 2, RequestKey: key}
	for _, c := range []struct {
		name string
		role domain.Role
		do   func(*Service) error
		want error
		last string
	}{
		{"sales changes a plan", domain.RoleSales, func(s *Service) error {
			_, err := s.ChangePlan(t.Context(), actor, ChangeInput{}, PlanFields{})
			return err
		}, ErrForbidden, "profile"},
		{"finance wins", domain.RoleFinance, func(s *Service) error {
			_, err := s.WinQuote(t.Context(), actor, SeenQuote{}, "", "", PlanFields{})
			return err
		}, ErrForbidden, "profile"},
		{"sales undoes", domain.RoleSales, func(s *Service) error { _, err := s.UndoWin(t.Context(), actor, seen, nil, "x"); return err }, ErrForbidden, "profile"},
		{"no key", domain.RoleOwner, func(s *Service) error {
			_, err := s.CancelJob(t.Context(), actor, ChangeInput{JobID: jobID}, "x")
			return err
		}, ErrBadRequestKey, "profile"},
		{"no such job", domain.RoleOwner, func(s *Service) error { _, err := s.CancelJob(t.Context(), actor, change, ""); return err }, ErrJobNotFound, "unknown"},
		{"not an id", domain.RoleOwner, func(s *Service) error { _, err := s.JobDetail(t.Context(), actor, "x"); return err }, ErrJobNotFound, "profile"},
		{"no such quote", domain.RoleOwner, func(s *Service) error {
			_, err := s.OpenForQuote(t.Context(), actor, SeenQuote{QuoteID: jobID, RequestKey: key}, PlanFields{})
			return err
		}, ErrQuoteNotFound, "see"},
		{"no such view", domain.RoleOwner, func(s *Service) error { _, err := s.Jobs(t.Context(), actor, "all"); return err }, ErrBadView, "profile"},
	} {
		s, f := setup(t, c.role)
		if err := c.do(s); !errors.Is(err, c.want) || f.calls[len(f.calls)-1] != c.last {
			t.Errorf("%s: %v after %v", c.name, err, f.calls)
		}
	}
}

// The version comes before the state, the state before the collections, and those before the fields.
func TestOrderInsideTheTransaction(t *testing.T) {
	s, f := setup(t, domain.RoleOwner)
	in := ChangeInput{JobID: jobID, Version: 1, RequestKey: key}
	f.job = &Job{ID: jobID, Status: domain.StatusCancelled, Version: 2, Amount: 100}
	cancel := func() error { _, err := s.CancelJob(t.Context(), actor, in, ""); return err }
	if err := cancel(); !errors.Is(err, ErrJobChanged) {
		t.Errorf("%v", err)
	}
	in.Version = 2
	if err := cancel(); !errors.Is(err, ErrNotAllowed) || slices.Contains(f.calls, "collected") {
		t.Errorf("%v %v", err, f.calls)
	}
	f.job.Status, f.job.QuoteID = domain.StatusActive, quoteID
	if err := cancel(); !errors.Is(err, ErrNotAllowed) {
		t.Errorf("a quote's job: %v", err)
	}
	f.job.QuoteID = ""
	var v ValidationError
	if err := cancel(); !errors.As(err, &v) || v[0].Field != "reason" || !slices.Contains(f.calls, "collected") || slices.Contains(f.calls, "change") {
		t.Errorf("%v %v", err, f.calls)
	}
	f.taken = true
	if _, err := s.CancelJob(t.Context(), actor, in, "x"); !errors.Is(err, ErrJobChanged) {
		t.Errorf("a change that lost the race: %v", err)
	}
}

// Plan "Görülen iş": a win is undone only with the job the screen showed.
func TestUndoNeedsTheSeenJob(t *testing.T) {
	in := SeenQuote{QuoteID: quoteID, Version: 2, RequestKey: key}
	for name, c := range map[string]struct {
		job  *Job
		seen *SeenJob
		want error
	}{
		"none, none seen":       {nil, nil, nil},
		"the one seen":          {&Job{ID: jobID, Status: domain.StatusActive, Version: 1}, &SeenJob{jobID, 1}, nil},
		"opened since":          {&Job{ID: jobID, Status: domain.StatusActive}, nil, ErrQuoteChanged},
		"planned anew since":    {&Job{ID: jobID, Status: domain.StatusActive, Version: 1}, &SeenJob{jobID, 0}, ErrQuoteChanged},
		"another job":           {&Job{ID: jobID, Status: domain.StatusActive}, &SeenJob{quoteID, 0}, ErrQuoteChanged},
		"seen, but there is no": {nil, &SeenJob{jobID, 0}, ErrQuoteChanged},
	} {
		s, f := setup(t, domain.RoleOwner)
		f.job = c.job
		_, err := s.UndoWin(t.Context(), actor, in, c.seen, " x ")
		if !errors.Is(err, c.want) {
			t.Errorf("%s: %v", name, err)
		}
		if want := err == nil && c.job != nil; (len(f.changes) == 1) != want || want && (f.changes[0].Reason != "x" || f.changes[0].Operation != domain.OpCancel) {
			t.Errorf("%s: %+v", name, f.changes)
		}
	}
}

// Plan Q-4: a repeat is compared with what was opened, and its months are not judged again.
func TestRepeatedOpening(t *testing.T) {
	s, f := setup(t, domain.RoleOwner)
	old := PlanFields{Template: domain.Single, Start: "2020-01"}
	f.byKey = &Job{ID: jobID, Seq: 3, CustomerID: customer, Title: "Depo", Amount: 100}
	f.plan = Plan{Template: domain.Single, Lines: []Line{{Month: month(t, "2020-01"), Amount: 100}}}
	in := DirectInput{CustomerID: customer, Title: " Depo ", Amount: 100, Plan: old, RequestKey: key}
	if o, err := s.OpenDirect(t.Context(), actor, in); err != nil || !o.Repeated || o.Job != (Ref{jobID, "İŞ-003"}) {
		t.Errorf("%+v, %v", o, err)
	}
	for name, change := range map[string]func(*DirectInput){
		"title": func(d *DirectInput) { d.Title = "Başka" }, "amount": func(d *DirectInput) { d.Amount = 200 }, "customer": func(d *DirectInput) { d.CustomerID = quoteID },
		"month": func(d *DirectInput) { d.Plan.Start = "2020-02" }, "template": func(d *DirectInput) {
			d.Plan = PlanFields{Template: domain.Manual, Lines: []LineFields{{Month: "2020-01", Amount: 100}}}
		},
	} {
		other := in
		change(&other)
		if o, err := s.OpenDirect(t.Context(), actor, other); !errors.Is(err, ErrSavedEarlier) || o.Job != (Ref{jobID, "İŞ-003"}) {
			t.Errorf("another %s: %+v, %v", name, o, err)
		}
	}
	if len(f.opened) != 0 {
		t.Errorf("%+v", f.opened)
	}
}

// AC-24: the total and the months are those of the listed jobs; a cancelled job counts nowhere.
func TestJobListAddsUp(t *testing.T) {
	jan, feb := month(t, "2027-01"), month(t, "2027-02")
	for _, c := range []struct {
		role  domain.Role
		view  JobStatus
		total Money
		only  string
	}{{domain.RoleOwner, domain.StatusActive, 300, ""}, {domain.RoleSales, domain.StatusActive, 300, "u1"}, {domain.RoleFinance, domain.StatusCancelled, 0, ""}} {
		s, f := setup(t, c.role)
		f.listed = []ListedJob{
			{Job: Job{ID: "a", CustomerID: customer, QuoteID: quoteID, Amount: 200}, Near: []Line{{Month: jan, Amount: 100}, {Month: feb, Amount: 100}}},
			{Job: Job{ID: "b", CustomerID: customer, Amount: 100}, Near: []Line{{Month: feb, Amount: 100}}},
		}
		l, err := s.Jobs(t.Context(), actor, c.view)
		if err != nil {
			t.Fatal(err)
		}
		var sum Money
		for _, m := range l.Months {
			sum += m.Total
		}
		if l.Total != c.total || sum != c.total || len(l.Months) != domain.MonthsShown || l.Months[0].Month != jan || f.only != c.only || l.OwnOnly != (c.only != "") ||
			l.MayOpen != (c.role == domain.RoleOwner) || f.from != jan || f.to != month(t, "2027-06") {
			t.Errorf("%s: %+v, asked %v to %v of %q", c.role, l, f.from, f.to, f.only)
		}
		if l.Rows[0].Customer != "Aras" || *l.Rows[0].Quote != (Ref{quoteID, "TKF-2027-001"}) || l.Rows[1].Quote != nil {
			t.Errorf("%+v", l.Rows)
		}
		if got := fmt.Sprint(l.Today.Format("2006-01-02"), l.DayEndsIn); got != "2027-01-0121h30m0s" {
			t.Errorf("%s", got)
		}
	}
}
