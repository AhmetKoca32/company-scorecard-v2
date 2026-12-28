package domain

import (
	"cmp"
	"slices"
	"strconv"
)

// Money is an amount in kuruş, net of VAT. Whole numbers only (docs/domain.md I-4).
type Money int64

// Lira is one Turkish lira. A contract and every line of its plan are whole liras.
const Lira Money = 100

// Bounds of a contract amount: 1 to 999.999.999 lira.
const (
	MinAmount = Lira
	MaxAmount = 999_999_999 * Lira
)

// CheckAmount returns the code of the first rule a contract amount breaks, or "".
func CheckAmount(m Money) string {
	switch {
	case m < MinAmount || m > MaxAmount:
		return CodeRange
	case m%Lira != 0:
		return CodeInvalid
	}
	return ""
}

// Template is how a contract amount is spread over months.
type Template string

// The templates.
const (
	Single       Template = "single"
	Installments Template = "installments"
	Monthly      Template = "monthly"
	Manual       Template = "manual"
)

// Limits of a plan.
const (
	MinMonths = 2  // of installments and of a monthly plan
	MaxMonths = 60 // of every plan: the last month is at most 59 after the first
	// The first month is at most a year back and two years ahead of the present one.
	MonthsBack  = 12
	MonthsAhead = 24
)

// LineFields is a line as a user enters it. Month is written as 2026-11.
type LineFields struct {
	Month  string
	Amount Money
}

// PlanFields is what a user enters for a plan. Each template reads its own fields: Start is the month of
// a single payment too, Count is of installments, End of a monthly plan, Lines of a manual one.
type PlanFields struct {
	Template Template
	Start    string
	Count    int
	End      string
	Lines    []LineFields
}

// Line is one month and the amount planned for it.
type Line struct {
	Month  Month
	Amount Money
}

// Window is where the first month of a plan may lie, both ends included.
type Window struct{ From, To Month }

// WindowOf is the window as of the present month. A job's plan in force may have begun earlier; a new plan
// may then go back as far as that.
func WindowOf(present Month, inForce []Line) Window {
	w := Window{present - MonthsBack, present + MonthsAhead}
	if len(inForce) > 0 {
		w.From = min(w.From, inForce[0].Month)
	}
	return w
}

// Holds reports whether m is inside.
func (w Window) Holds(m Month) bool { return m >= w.From && m <= w.To }

// Spread gives the lines of a plan for a contract amount, or a ValidationError with every refused field.
// The lines come in the order of their months and add up to amount exactly. A nil window judges no
// months: a repeated request is compared with what it stored, whatever month it is now. The amount
// itself is the caller's to check; with one CheckAmount refuses, only the other fields are judged.
func (p PlanFields) Spread(amount Money, w *Window) ([]Line, error) {
	var v ValidationError
	var lines []Line
	switch p.Template {
	case Single, Installments, Monthly:
		lines = p.even(amount, w, &v)
	case Manual:
		lines = p.manual(amount, w, &v)
	case "":
		v.Add("plan.template", CodeRequired)
	default:
		v.Add("plan.template", CodeInvalid)
	}
	if len(v) > 0 {
		return nil, v
	}
	return lines, nil
}

func (p PlanFields) even(amount Money, w *Window, v *ValidationError) []Line {
	start, code := readMonth(p.Start)
	if code == "" && w != nil && !w.Holds(start) {
		code = CodeRange
	}
	v.Add("plan.start", code)
	n, field := 1, "plan.start"
	switch p.Template {
	case Installments:
		n, field = p.Count, "plan.count"
		if n < MinMonths || n > MaxMonths {
			v.Add(field, CodeRange)
		}
	case Monthly:
		field = "plan.end"
		end, code := readMonth(p.End)
		if code != "" {
			v.Add(field, code)
		} else if start, ok := ParseMonth(p.Start); ok {
			if n = int(end-start) + 1; n < MinMonths || n > MaxMonths {
				v.Add(field, CodeRange)
			}
		}
	}
	if len(*v) > 0 || CheckAmount(amount) != "" {
		return nil
	}
	if int64(amount/Lira) < int64(n) {
		v.Add(field, CodeTooThin)
		return nil
	}
	lines := make([]Line, n)
	for i, a := range divide(amount, n) {
		lines[i] = Line{start + Month(i), a}
	}
	return lines
}

// divide splits whole liras into n parts that add up to total and differ by one lira at most: what does
// not divide is added one by one from the first part on.
func divide(total Money, n int) []Money {
	liras, parts := int64(total/Lira), int64(n)
	out := make([]Money, n)
	for i := range out {
		out[i] = Money(liras/parts) * Lira
		if int64(i) < liras%parts {
			out[i] += Lira
		}
	}
	return out
}

func (p PlanFields) manual(amount Money, w *Window, v *ValidationError) []Line {
	switch {
	case len(p.Lines) == 0:
		v.Add("plan.lines", CodeRequired)
		return nil
	case len(p.Lines) > MaxMonths:
		v.Add("plan.lines", CodeTooMany)
		return nil
	}
	lines, codes := make([]Line, len(p.Lines)), make([]string, len(p.Lines))
	first, seen := Month(-1), map[Month]bool{}
	for i, l := range p.Lines {
		m, code := readMonth(l.Month)
		if code == "" && seen[m] {
			code = CodeTwice
		}
		if code == "" {
			seen[m] = true
			if (w == nil || m >= w.From) && (first < 0 || m < first) {
				first = m
			}
		}
		lines[i], codes[i] = Line{m, l.Amount}, code
	}
	var total Money
	amounts := true
	for i, l := range lines {
		if codes[i] == "" && ((w != nil && (l.Month < w.From || (l.Month == first && l.Month > w.To))) || l.Month >= first+MaxMonths) {
			codes[i] = CodeRange
		}
		at := "plan.lines." + strconv.Itoa(i)
		v.Add(at+".month", codes[i])
		code := CheckAmount(l.Amount)
		v.Add(at+".amount_kurus", code)
		amounts = amounts && code == ""
		total += l.Amount
	}
	if amounts && CheckAmount(amount) == "" {
		switch {
		case total < amount:
			v.Add("plan.lines", CodeTooLittle)
		case total > amount:
			v.Add("plan.lines", CodeTooMuch)
		}
	}
	slices.SortFunc(lines, func(a, b Line) int { return cmp.Compare(a.Month, b.Month) })
	return lines
}

func readMonth(s string) (Month, string) {
	if s == "" {
		return 0, CodeRequired
	}
	m, ok := ParseMonth(s)
	if !ok {
		return 0, CodeInvalid
	}
	return m, ""
}

// ContractOf is the contract amount of a monthly plan entered with the amount of one month. The code
// refuses that amount or what it comes to; months that cannot be read are left to Spread.
func (p PlanFields) ContractOf(monthly Money) (Money, string) {
	if code := CheckAmount(monthly); code != "" {
		return 0, code
	}
	start, ok1 := ParseMonth(p.Start)
	end, ok2 := ParseMonth(p.End)
	n := end - start + 1
	if !ok1 || !ok2 || n < MinMonths || n > MaxMonths {
		return 0, ""
	}
	total := monthly * Money(n)
	return total, CheckAmount(total)
}
