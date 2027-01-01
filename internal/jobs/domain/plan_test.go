package domain

import (
	"encoding/json"
	"math/rand/v2"
	"os"
	"slices"
	"strings"
	"testing"
)

type planCase struct {
	Name    string
	Amount  int64
	InForce string
	Plan    struct {
		Template, Start, End string
		Count                int
		Lines                [][2]any
	}
	Lines  [][2]any
	Errors []string
}

func month(t *testing.T, s string) Month {
	t.Helper()
	m, ok := ParseMonth(s)
	if !ok {
		t.Fatalf("%q is no month", s)
	}
	return m
}

func codes(err error) []string {
	if err == nil {
		return nil
	}
	return strings.Split(strings.TrimPrefix(err.Error(), "invalid input: "), ", ")
}

// AC-6: the examples of the file, which web/src/jobs/plan.test.ts runs too.
func TestPlanCases(t *testing.T) {
	raw, err := os.ReadFile("testdata/plan_cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Present string
		Cases   []planCase
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatal(err)
	}
	if len(file.Cases) < 30 {
		t.Fatalf("%d cases", len(file.Cases))
	}
	for _, c := range file.Cases {
		f := PlanFields{Template: Template(c.Plan.Template), Start: c.Plan.Start, End: c.Plan.End, Count: c.Plan.Count}
		for _, l := range c.Plan.Lines {
			f.Lines = append(f.Lines, LineFields{l[0].(string), Money(l[1].(float64)) * Lira})
		}
		var inForce []Line
		if c.InForce != "" {
			inForce = []Line{{Month: month(t, c.InForce)}}
		}
		w := WindowOf(month(t, file.Present), inForce)
		got, err := f.Spread(Money(c.Amount)*Lira, &w)
		if !slices.Equal(codes(err), c.Errors) {
			t.Errorf("%s: refused %v, want %v", c.Name, codes(err), c.Errors)
		}
		var want []Line
		for _, l := range c.Lines {
			want = append(want, Line{month(t, l[0].(string)), Money(l[1].(float64)) * Lira})
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s: %v, want %v", c.Name, got, want)
		}
	}
}

// AC-7, property: whatever the amount and the number of months, the lines add up to the contract and no
// two differ by more than a lira.
func TestPlanAddsUp(t *testing.T) {
	r := rand.New(rand.NewPCG(10, 7))
	start := Month(2027 * 12)
	for i := range 5000 {
		n := MinMonths + r.IntN(MaxMonths-MinMonths+1)
		top := int64(999_999_999)
		if i%2 == 0 {
			top = 200 // small amounts, where the rest matters
		}
		amount := Money(int64(n)+r.Int64N(top-int64(n)+1)) * Lira
		for _, f := range []PlanFields{{Template: Installments, Start: start.String(), Count: n}, {Template: Monthly, Start: start.String(), End: (start + Month(n-1)).String()}} {
			lines, err := f.Spread(amount, nil)
			if err != nil || len(lines) != n {
				t.Fatalf("%d over %d: %d lines, %v", amount, n, len(lines), err)
			}
			var total Money
			for k, l := range lines {
				total += l.Amount
				if l.Month != start+Month(k) || l.Amount%Lira != 0 || l.Amount < Lira || (k > 0 && l.Amount > lines[k-1].Amount) {
					t.Fatalf("%d over %d: line %d is %+v", amount, n, k, l)
				}
			}
			if total != amount || lines[0].Amount-lines[n-1].Amount > Lira {
				t.Fatalf("%d over %d: the lines give %d, from %d to %d", amount, n, total, lines[0].Amount, lines[n-1].Amount)
			}
		}
	}
}

// AC-8
func TestMonthlyContract(t *testing.T) {
	year := PlanFields{Template: Monthly, Start: "2027-01", End: "2027-12"}
	for _, c := range []struct {
		monthly, want Money
		plan          PlanFields
		code          string
	}{
		{15_000 * Lira, 180_000 * Lira, year, ""},
		{83_333_333 * Lira, 999_999_996 * Lira, year, ""},
		{83_333_334 * Lira, 1_000_000_008 * Lira, year, CodeRange},
		{0, 0, year, CodeRange},
		{MaxAmount + Lira, 0, year, CodeRange},
		{15_050, 0, year, CodeInvalid},
		{15_000 * Lira, 0, PlanFields{Template: Monthly, Start: "2027-01"}, ""},                 // the end is Spread's to refuse
		{15_000 * Lira, 0, PlanFields{Template: Monthly, Start: "2027-01", End: "2199-01"}, ""}, // and so is this one
	} {
		if got, code := c.plan.ContractOf(c.monthly); got != c.want || code != c.code {
			t.Errorf("%d a month: %d %q, want %d %q", c.monthly, got, code, c.want, c.code)
		}
	}
}

// AC-9: 1 and 60 lines are a plan, 61 are not.
func TestManualPlan(t *testing.T) {
	start := Month(2027 * 12)
	w := WindowOf(start, nil)
	of := func(n int) (f PlanFields, amount Money) {
		f.Template = Manual
		for i := range n {
			f.Lines = append(f.Lines, LineFields{(start + Month(i)).String(), Lira})
		}
		return f, Money(n) * Lira
	}
	for n, want := range map[int]string{1: "", 60: "", 61: "plan.lines: too_many", 0: "plan.lines: required"} {
		f, amount := of(n)
		lines, err := f.Spread(amount, &w)
		if got := strings.Join(codes(err), ""); got != want || (want == "" && len(lines) != n) {
			t.Errorf("%d lines: %q", n, got)
		}
	}
	// every wrong line is named, and the sum is not judged on top of them
	f := PlanFields{Template: Manual, Lines: []LineFields{{"", Lira}, {"2027-13", Lira}, {"2027-01", 150}, {"2027-02", MaxAmount + Lira}, {"2027-02", Lira}}}
	_, err := f.Spread(5*Lira, &w)
	if got, want := strings.Join(codes(err), " | "), "plan.lines.0.month: required | plan.lines.1.month: invalid | plan.lines.2.amount_kurus: invalid | plan.lines.3.amount_kurus: out_of_range | plan.lines.4.month: repeated"; got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

// AC-10
func TestPlanBounds(t *testing.T) {
	present := Month(2026*12 + 11)
	w := WindowOf(present, nil)
	at := func(d int) string { return (present + Month(d)).String() }
	for name, c := range map[string]struct {
		plan PlanFields
		ok   bool
	}{
		"2 installments":      {PlanFields{Template: Installments, Start: at(0), Count: 2}, true},
		"60 installments":     {PlanFields{Template: Installments, Start: at(0), Count: 60}, true},
		"1 installment":       {PlanFields{Template: Installments, Start: at(0), Count: 1}, false},
		"61 installments":     {PlanFields{Template: Installments, Start: at(0), Count: 61}, false},
		"-3 installments":     {PlanFields{Template: Installments, Start: at(0), Count: -3}, false},
		"12 back":             {PlanFields{Template: Installments, Start: at(-12), Count: 2}, true},
		"13 back":             {PlanFields{Template: Installments, Start: at(-13), Count: 2}, false},
		"24 ahead":            {PlanFields{Template: Monthly, Start: at(24), End: at(24 + 59)}, true},
		"25 ahead":            {PlanFields{Template: Monthly, Start: at(25), End: at(26)}, false},
		"59 after the first":  {PlanFields{Template: Monthly, Start: at(0), End: at(59)}, true},
		"60 after the first":  {PlanFields{Template: Monthly, Start: at(0), End: at(60)}, false},
		"an unknown template": {PlanFields{Template: "weekly", Start: at(0)}, false},
	} {
		if _, err := c.plan.Spread(1000*Lira, &w); (err == nil) != c.ok {
			t.Errorf("%s: %v", name, err)
		}
	}
	// 60 months take 60 liras; without a window the months are not judged
	f := PlanFields{Template: Installments, Start: at(-200), Count: 60}
	if _, err := f.Spread(59*Lira, nil); strings.Join(codes(err), "") != "plan.count: too_many_months" {
		t.Errorf("59 liras over 60 months: %v", err)
	}
	if lines, err := f.Spread(60*Lira, nil); err != nil || len(lines) != 60 {
		t.Errorf("60 liras over 60 months: %v", err)
	}
	// an amount that is refused elsewhere: the other fields are still judged
	if lines, err := (PlanFields{Template: Single, Start: at(0)}).Spread(0, &w); lines != nil || err != nil {
		t.Errorf("%v %v", lines, err)
	}
}
