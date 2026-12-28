package domain

import (
	"errors"
	"math/rand/v2"
	"strings"
	"testing"
	"time"
)

func day(s string) time.Time {
	d, err := time.Parse(DateLayout, s)
	if err != nil {
		panic(err)
	}
	return d
}

// codes flattens a validation error to "field:code" pairs.
func codes(t *testing.T, err error) string {
	t.Helper()
	if err == nil {
		return ""
	}
	var v ValidationError
	if !errors.As(err, &v) {
		t.Fatalf("want a ValidationError, got %v", err)
	}
	var out []string
	for _, f := range v {
		out = append(out, f.Field+":"+f.Code)
	}
	return strings.Join(out, " ")
}

func TestCustomerValidation(t *testing.T) {
	long := func(n int) string { return strings.Repeat("ş", n) } // characters, not bytes
	many := func(n int) []string {
		var out []string
		for i := range n {
			out = append(out, "t"+strings.Repeat("x", i))
		}
		return out
	}
	for name, c := range map[string]struct {
		in   CustomerFields
		want string
	}{
		"title only":            {CustomerFields{Title: "Aras"}, ""},
		"everything, at limits": {CustomerFields{Title: long(200), ContactName: long(200), Phone: long(50), Email: strings.Repeat("a", 60) + "@" + strings.Repeat("b.", 95) + "co", Tags: many(10)}, ""},
		"no title":              {CustomerFields{Title: " \t "}, "title:required"},
		"title too long":        {CustomerFields{Title: long(201)}, "title:too_long"},
		"contact too long":      {CustomerFields{Title: "A", ContactName: long(201)}, "contact_name:too_long"},
		"phone too long":        {CustomerFields{Title: "A", Phone: long(51)}, "phone:too_long"},
		"e-mail too long":       {CustomerFields{Title: "A", Email: strings.Repeat("a", 250) + "@b.co"}, "email:too_long"},
		"e-mail without a host": {CustomerFields{Title: "A", Email: "ayse"}, "email:invalid"},
		"e-mail without a dot":  {CustomerFields{Title: "A", Email: "ayse@firma"}, "email:invalid"},
		"e-mail with a name":    {CustomerFields{Title: "A", Email: "Ayşe <a@b.co>"}, "email:invalid"},
		"eleven tags":           {CustomerFields{Title: "A", Tags: many(11)}, "tags:too_long"},
		"tag of 31":             {CustomerFields{Title: "A", Tags: []string{long(31)}}, "tags:too_long"},
		"tag of 30":             {CustomerFields{Title: "A", Tags: []string{long(30)}}, ""},
		"NUL in the title":      {CustomerFields{Title: "A\x00B"}, "title:invalid"},
		"control in the phone":  {CustomerFields{Title: "A", Phone: "1\x1b2"}, "phone:invalid"},
		"control in a tag":      {CustomerFields{Title: "A", Tags: []string{"a\x07"}}, "tags:invalid"},
		"title of U+200B":       {CustomerFields{Title: "\u200b"}, "title:required"},
		"title of U+3164":       {CustomerFields{Title: "\u3164 \u200d"}, "title:required"},
		"title of braille":      {CustomerFields{Title: "\u2800"}, "title:required"},
		"a joiner in an emoji":  {CustomerFields{Title: "👩\u200d🔧 Usta"}, ""},
		"several at once":       {CustomerFields{Email: "x"}, "title:required email:invalid"},
	} {
		if got := codes(t, c.in.Normalized().Validate()); got != c.want {
			t.Errorf("%s: got %q, want %q", name, got, c.want)
		}
	}
	got := CustomerFields{Title: "\ufeff  Aras\tKar\u200bgo\r\n \u2060", Tags: []string{" izmir ", "", "\u3164", "izmir\u200b", "lojistik"}}.Normalized()
	if !got.Equal(CustomerFields{Title: "Aras Kargo", Tags: []string{"izmir", "lojistik"}}) {
		t.Errorf("a tab becomes a space, ends are trimmed, zero-width characters, empty and repeated tags go: %+v", got)
	}
}

func TestQuoteValidation(t *testing.T) {
	today := day("2026-12-27")
	good := QuoteFields{CustomerID: "c", Title: "Depo\tyazılımı", Amount: 395_000 * Lira, ValidUntil: "2027-01-26"}
	for name, c := range map[string]struct {
		edit func(*QuoteFields)
		want string
	}{
		"good":            {func(*QuoteFields) {}, ""},
		"no customer":     {func(q *QuoteFields) { q.CustomerID = "" }, "customer_id:required"},
		"no title":        {func(q *QuoteFields) { q.Title = " " }, "title:required"},
		"title of 200":    {func(q *QuoteFields) { q.Title = strings.Repeat("ğ", 200) }, ""},
		"title of 201":    {func(q *QuoteFields) { q.Title = strings.Repeat("ğ", 201) }, "title:too_long"},
		"title of U+200B": {func(q *QuoteFields) { q.Title = "\u200b \ufeff" }, "title:required"},
		"NUL in title":    {func(q *QuoteFields) { q.Title = "a\x00" }, "title:invalid"},
		"amount 0":        {func(q *QuoteFields) { q.Amount = 0 }, "amount_kurus:out_of_range"},
		"amount below 0":  {func(q *QuoteFields) { q.Amount = -Lira }, "amount_kurus:out_of_range"},
		"amount 1":        {func(q *QuoteFields) { q.Amount = Lira }, ""},
		"amount at most":  {func(q *QuoteFields) { q.Amount = 999_999_999 * Lira }, ""},
		"amount above":    {func(q *QuoteFields) { q.Amount = 1_000_000_000 * Lira }, "amount_kurus:out_of_range"},
		"amount of 395,5": {func(q *QuoteFields) { q.Amount = 39_550 }, "amount_kurus:invalid"},
		"no date":         {func(q *QuoteFields) { q.ValidUntil = "" }, "valid_until:required"},
		"not a date":      {func(q *QuoteFields) { q.ValidUntil = "2027-02-30" }, "valid_until:invalid"},
		"all wrong": {func(q *QuoteFields) { *q = QuoteFields{} },
			"customer_id:required title:required amount_kurus:out_of_range valid_until:required"},
	} {
		q := good
		c.edit(&q)
		if got := codes(t, q.Normalized().Validate(today)); got != c.want {
			t.Errorf("%s: got %q, want %q", name, got, c.want)
		}
	}
	if got := (CustomerFields{Title: "👩\u200d🔧"}).Normalized().Title; got != "👩\u200d🔧" {
		t.Errorf("a joiner carries meaning and stays, got %q", got)
	}
	if got := good.Normalized().Title; got != "Depo yazılımı" {
		t.Errorf("a pasted tab becomes a space, got %q", got)
	}
}

func TestValidUntilBounds(t *testing.T) {
	for _, c := range []struct{ today, until, want string }{
		{"2026-12-27", "2026-12-26", CodePast},
		{"2026-12-27", "2026-12-27", ""},
		{"2026-12-27", "2028-12-27", ""},
		{"2026-12-27", "2028-12-28", CodeTooFar},
		// 29 February has no counterpart two years on
		{"2028-02-29", "2030-02-28", ""},
		{"2028-02-29", "2030-03-01", CodeTooFar},
		{"2026-02-28", "2028-02-28", ""},
		{"2026-02-28", "2028-02-29", CodeTooFar},
	} {
		if got := checkValidUntil(c.until, day(c.today)); got != c.want {
			t.Errorf("today %s, until %s: got %q, want %q", c.today, c.until, got, c.want)
		}
	}
}

func TestQuoteNumberFormat(t *testing.T) {
	for seq, want := range map[int]string{1: "TKF-2027-001", 42: "TKF-2027-042", 999: "TKF-2027-999", 1000: "TKF-2027-1000"} {
		if got := Number(2027, seq); got != want {
			t.Errorf("%d: got %s, want %s", seq, got, want)
		}
	}
}

// AC-7: days left and age follow the organization's calendar, not UTC's.
func TestDaysLeftAndAge(t *testing.T) {
	ist, err := time.LoadLocation("Europe/Istanbul")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 31, 23, 30, 0, 0, time.UTC) // 1 January in Istanbul
	if got := DayOf(now, ist); !got.Equal(day("2027-01-01")) {
		t.Fatalf("Istanbul's day is 1 January, got %s", got)
	}
	if got := DayOf(now, time.UTC); !got.Equal(day("2026-12-31")) {
		t.Fatalf("UTC's day is 31 December, got %s", got)
	}
	today := DayOf(now, ist)
	for until, want := range map[string]int{"2027-01-08": 7, "2027-01-02": 1, "2027-01-01": 0, "2026-12-31": -1} {
		if got := DaysBetween(today, day(until)); got != want {
			t.Errorf("until %s: %d days left, want %d", until, got, want)
		}
	}
	opened := time.Date(2026, 12, 30, 20, 59, 0, 0, time.UTC) // 23:59 on the 30th in Istanbul
	if got := DaysBetween(DayOf(opened, ist), today); got != 2 {
		t.Errorf("age = %d, want 2", got)
	}
	// a day of 23 hours is still one day
	ny, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	a, b := time.Date(2026, 3, 7, 12, 0, 0, 0, ny), time.Date(2026, 3, 9, 1, 0, 0, 0, ny)
	if got := DaysBetween(DayOf(a, ny), DayOf(b, ny)); got != 2 {
		t.Errorf("across the clock change: %d, want 2", got)
	}
}

func TestExpiryBuckets(t *testing.T) {
	for left, want := range map[int]ExpiryGroup{-400: GroupExpired, -1: GroupExpired, 0: GroupWithin7, 7: GroupWithin7,
		8: Group8To14, 14: Group8To14, 15: Group15AndMore, 730: Group15AndMore} {
		if got := GroupOf(left); got != want {
			t.Errorf("%d days left: %s, want %s", left, got, want)
		}
	}
	empty := Summarize(nil, day("2027-01-01"))
	if len(empty.Groups) != 4 || empty.Count != 0 {
		t.Fatalf("an empty group stays in the split: %+v", empty)
	}
}

// randomQuotes makes a list from a seeded source, so a failure repeats.
func randomQuotes(r *rand.Rand, today time.Time) []Quote {
	quotes := make([]Quote, r.IntN(40))
	for i := range quotes {
		quotes[i] = Quote{Amount: Money(1+r.Int64N(999_999_999)) * Lira, ValidUntil: today.AddDate(0, 0, r.IntN(60)-20)}
	}
	return quotes
}

// Property: the total and the count are those of the rows, expired ones included.
func TestListSummaryMatchesRows(t *testing.T) {
	r, today := rand.New(rand.NewPCG(5, 1)), day("2027-01-01")
	for range 500 {
		quotes := randomQuotes(r, today)
		var total Money
		for _, q := range quotes {
			total += q.Amount
		}
		if s := Summarize(quotes, today); s.Total != total || s.Count != len(quotes) {
			t.Fatalf("%d quotes worth %d, summary says %+v", len(quotes), total, s)
		}
	}
}

// Property: every quote is in exactly one group, so the groups add up to the total.
func TestBucketsSumToTotal(t *testing.T) {
	r, today := rand.New(rand.NewPCG(5, 2)), day("2027-01-01")
	for range 500 {
		s := Summarize(randomQuotes(r, today), today)
		var total Money
		count := 0
		for _, g := range s.Groups {
			total += g.Total
			count += g.Count
		}
		if total != s.Total || count != s.Count {
			t.Fatalf("groups give %d in %d, the total is %d in %d", total, count, s.Total, s.Count)
		}
	}
}

func TestAccessMatrix(t *testing.T) {
	all := []Action{ReadCustomers, AddCustomer, ReadQuotes, OpenQuote, ChangeQuote, UndoWin}
	for role, want := range map[Role][6]bool{
		RoleOwner: {true, true, true, true, true, true}, RoleSales: {true, true, true, true, true, false},
		RoleFinance: {true, false, true, false, false, false}, RoleViewer: {},
		"": {}, "Owner": {}, "admin": {},
	} {
		for i, a := range all {
			if got := role.May(a); got != want[i] {
				t.Errorf("%q %s: %v, want %v", role, a, got, want[i])
			}
		}
	}
	for role, want := range map[Role]bool{RoleOwner: true, RoleFinance: true, RoleSales: false, RoleViewer: false, "": false} {
		if role.SeesEveryQuote() != want {
			t.Errorf("%q sees every quote: want %v", role, want)
		}
	}
}
