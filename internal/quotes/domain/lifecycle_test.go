package domain

import (
	"slices"
	"strings"
	"testing"
	"time"
)

var (
	allStatuses   = []QuoteStatus{StatusDraft, StatusSent, StatusRevising, StatusWon, StatusLost, StatusAbandoned}
	allOperations = []Operation{OpSend, OpRevise, OpWin, OpLose, OpAbandon, OpUndo}
)

// The table of spec 0007 with the undoing of spec 0010, cell by cell. An empty cell is refused.
func TestTransitions(t *testing.T) {
	table := map[QuoteStatus][6]QuoteStatus{
		StatusDraft:     {StatusSent, StatusDraft, "", "", StatusAbandoned, ""},
		StatusSent:      {"", StatusRevising, StatusWon, StatusLost, StatusAbandoned, ""},
		StatusRevising:  {StatusSent, StatusRevising, "", StatusLost, StatusAbandoned, ""},
		StatusWon:       {"", "", "", "", "", StatusSent},
		StatusLost:      {},
		StatusAbandoned: {},
	}
	for _, from := range allStatuses {
		for i, op := range allOperations {
			want := table[from][i]
			if got, ok := from.After(op); got != want || ok != (want != "") {
				t.Errorf("%s, %s: %q %v, want %q", from, op, got, ok, want)
			}
		}
		if open := slices.Contains(OpenStatuses, from); from.Concluded() == open || slices.Contains(Outcomes, from) == open {
			t.Errorf("%s is either open or an outcome", from)
		}
	}
	for _, s := range []QuoteStatus{"", "Draft", "paused"} {
		for _, op := range allOperations {
			if _, ok := s.After(op); ok {
				t.Errorf("an unknown state %q allows %s", s, op)
			}
		}
	}
	for from, want := range map[QuoteStatus]string{StatusDraft: "[abandoned]", StatusSent: "[won lost abandoned]", StatusRevising: "[lost abandoned]", StatusWon: "[]"} {
		var got []string
		for _, o := range from.OutcomesFrom() {
			got = append(got, string(o))
		}
		if s := "[" + strings.Join(got, " ") + "]"; s != want {
			t.Errorf("%s can end as %s, want %s", from, s, want)
		}
	}
}

func TestRevisionValidation(t *testing.T) {
	today := day("2026-12-27")
	good := RevisionFields{Amount: 395_000 * Lira, ValidUntil: "2027-01-26", Note: "Kapsam\ndaraldı"}
	for name, c := range map[string]struct {
		edit func(*RevisionFields)
		want string
	}{
		"good":            {func(*RevisionFields) {}, ""},
		"amount 0":        {func(r *RevisionFields) { r.Amount = 0 }, "amount_kurus:out_of_range"},
		"amount at most":  {func(r *RevisionFields) { r.Amount = MaxAmount }, ""},
		"amount above":    {func(r *RevisionFields) { r.Amount = 1_000_000_000 * Lira }, "amount_kurus:out_of_range"},
		"amount of 395,5": {func(r *RevisionFields) { r.Amount = 39_550 }, "amount_kurus:invalid"},
		"yesterday":       {func(r *RevisionFields) { r.ValidUntil = "2026-12-26" }, "valid_until:past"},
		"today":           {func(r *RevisionFields) { r.ValidUntil = "2026-12-27" }, ""},
		"two years":       {func(r *RevisionFields) { r.ValidUntil = "2028-12-27" }, ""},
		"beyond":          {func(r *RevisionFields) { r.ValidUntil = "2028-12-28" }, "valid_until:too_far"},
		"no note":         {func(r *RevisionFields) { r.Note = "" }, "note:required"},
		"a blank note":    {func(r *RevisionFields) { r.Note = " \n\t\u200b" }, "note:required"},
		"an unseen note":  {func(r *RevisionFields) { r.Note = "\u3164\u2800" }, "note:required"},
		"note of 1":       {func(r *RevisionFields) { r.Note = "x" }, ""},
		"note of 500":     {func(r *RevisionFields) { r.Note = strings.Repeat("ş", 500) }, ""},
		"note of 501":     {func(r *RevisionFields) { r.Note = strings.Repeat("ş", 501) }, "note:too_long"},
		"NUL in the note": {func(r *RevisionFields) { r.Note = "a\x00" }, "note:invalid"},
		"all wrong":       {func(r *RevisionFields) { *r = RevisionFields{} }, "amount_kurus:out_of_range valid_until:required note:required"},
	} {
		r := good
		c.edit(&r)
		if got := codes(t, r.Normalized().Validate(today)); got != c.want {
			t.Errorf("%s: got %q, want %q", name, got, c.want)
		}
	}
	if got := good.Normalized().Note; got != "Kapsam daraldı" {
		t.Errorf("a line break becomes a space, got %q", got)
	}
}

func TestCloseValidation(t *testing.T) {
	for name, c := range map[string]struct {
		in   CloseFields
		want string
	}{
		"won":                    {CloseFields{Outcome: StatusWon}, ""},
		"won with a note":        {CloseFields{Outcome: StatusWon, Note: "imzalandı"}, ""},
		"abandoned":              {CloseFields{Outcome: StatusAbandoned}, ""},
		"lost to the price":      {CloseFields{Outcome: StatusLost, Reason: ReasonPrice}, ""},
		"lost to a competitor":   {CloseFields{Outcome: StatusLost, Reason: ReasonCompetitor}, ""},
		"lost to timing":         {CloseFields{Outcome: StatusLost, Reason: ReasonTiming, Note: "bütçe"}, ""},
		"lost, other, note":      {CloseFields{Outcome: StatusLost, Reason: ReasonOther, Note: "x"}, ""},
		"lost, other, no note":   {CloseFields{Outcome: StatusLost, Reason: ReasonOther}, "note:required"},
		"lost, other, blank":     {CloseFields{Outcome: StatusLost, Reason: ReasonOther, Note: " \u200b"}, "note:required"},
		"lost without a reason":  {CloseFields{Outcome: StatusLost}, "reason:required"},
		"lost, unknown reason":   {CloseFields{Outcome: StatusLost, Reason: "weather"}, "reason:invalid"},
		"won with a reason":      {CloseFields{Outcome: StatusWon, Reason: ReasonPrice}, "reason:invalid"},
		"abandoned, reason":      {CloseFields{Outcome: StatusAbandoned, Reason: ReasonTiming}, "reason:invalid"},
		"note of 500":            {CloseFields{Outcome: StatusWon, Note: strings.Repeat("ş", 500)}, ""},
		"note of 501":            {CloseFields{Outcome: StatusWon, Note: strings.Repeat("ş", 501)}, "note:too_long"},
		"no outcome":             {CloseFields{}, "outcome:required"},
		"an outcome that is not": {CloseFields{Outcome: StatusSent}, "outcome:invalid"},
	} {
		if got := codes(t, c.in.Normalized().Validate()); got != c.want {
			t.Errorf("%s: got %q, want %q", name, got, c.want)
		}
	}
	if got := (CloseFields{Outcome: StatusWon, Note: "\u3164 \u2800"}).Normalized().Note; got != "" {
		t.Errorf("an optional note that shows nothing is no note, got %q", got)
	}
}

// AC-9, the examples of the spec.
func TestWinRate(t *testing.T) {
	of := func(won, lost, abandoned int, wonLira, lostLira Money) []Quote {
		var out []Quote
		add := func(n int, s QuoteStatus, total Money) {
			for i := range n {
				q := Quote{Status: s, Amount: total / Money(n)}
				if i == 0 {
					q.Amount += total % Money(n)
				}
				out = append(out, q)
			}
		}
		add(won, StatusWon, wonLira*Lira)
		add(lost, StatusLost, lostLira*Lira)
		add(abandoned, StatusAbandoned, 5_000_000*Lira)
		return out
	}
	for _, c := range []struct {
		name     string
		quotes   []Quote
		want     WinRate
		wantRate bool
	}{
		{"six, two and one abandoned", of(6, 2, 1, 1_700_000, 800_000), WinRate{75, 68}, true},
		{"one of eight: 12,5 goes up", of(1, 7, 0, 1, 7), WinRate{13, 13}, true},
		{"one of three", of(1, 2, 0, 2, 1), WinRate{33, 67}, true},
		{"only won", of(3, 0, 0, 10, 0), WinRate{100, 100}, true},
		{"only lost", of(0, 3, 2, 0, 10), WinRate{0, 0}, true},
		{"only abandoned", of(0, 0, 2, 0, 0), WinRate{}, false},
		{"nothing", nil, WinRate{}, false},
		{"open quotes do not count", []Quote{{Status: StatusSent, Amount: Lira}}, WinRate{}, false},
	} {
		if got, ok := RecordOf(c.quotes).WinRate(); got != c.want || ok != c.wantRate {
			t.Errorf("%s: %+v %v, want %+v %v", c.name, got, ok, c.want, c.wantRate)
		}
	}
	// sums whose product with 200 passes 64 bits
	huge := Record{Won: OutcomeTotal{Total: 3 << 60, Count: 1}, Lost: OutcomeTotal{Total: 1 << 60, Count: 1}}
	if got, _ := huge.WinRate(); got != (WinRate{50, 75}) {
		t.Errorf("huge amounts: %+v", got)
	}
	r := RecordOf(of(6, 2, 1, 1_700_000, 800_000))
	if r.Won != (OutcomeTotal{1_700_000 * Lira, 6}) || r.Lost != (OutcomeTotal{800_000 * Lira, 2}) || r.Abandoned != (OutcomeTotal{5_000_000 * Lira, 1}) {
		t.Errorf("the record adds up its quotes: %+v", r)
	}
}

func zone(t *testing.T, name string) *time.Location {
	t.Helper()
	l, err := time.LoadLocation(name)
	if err != nil {
		t.Fatal(err)
	}
	return l
}

// AC-10
func TestQuarterBounds(t *testing.T) {
	ist, ny := zone(t, "Europe/Istanbul"), zone(t, "America/New_York")
	at := time.Date(2026, 12, 31, 23, 30, 0, 0, time.UTC)
	if a, b := QuarterOf(at, ist), QuarterOf(at, ny); a != (Quarter{2027, 1}) || b != (Quarter{2026, 4}) {
		t.Errorf("one instant is in %s in Istanbul and in %s in New York", a, b)
	}
	from, to := Quarter{2027, 1}.Bounds(ist)
	if !from.Equal(time.Date(2026, 12, 31, 21, 0, 0, 0, time.UTC)) || !to.Equal(time.Date(2027, 3, 31, 21, 0, 0, 0, time.UTC)) {
		t.Errorf("Istanbul's first quarter: %s to %s", from.UTC(), to.UTC())
	}
	for _, loc := range []*time.Location{ist, ny} {
		for n := 1; n <= 4; n++ {
			q := Quarter{2026, n}
			from, to := q.Bounds(loc)
			if QuarterOf(from, loc) != q || QuarterOf(to.Add(-time.Nanosecond), loc) != q || QuarterOf(to, loc) == q || QuarterOf(from.Add(-time.Nanosecond), loc) == q {
				t.Errorf("%s in %s does not hold exactly its own instants", q, loc)
			}
		}
	}
	for s, want := range map[string]Quarter{"2026-Q4": {2026, 4}, "2027-Q1": {2027, 1}} {
		if got, ok := ParseQuarter(s); !ok || got != want || got.String() != s {
			t.Errorf("%s: %+v %v", s, got, ok)
		}
	}
	for _, s := range []string{"", "2026-Q5", "2026-Q0", "2026-q4", "2026-Q44", "0000-Q1", "2026Q4", " 2026-Q4", "2026-Q4\n"} {
		if got, ok := ParseQuarter(s); ok {
			t.Errorf("%q read as %+v", s, got)
		}
	}
	var back []string
	for _, q := range (Quarter{2027, 2}).QuartersBack(Quarter{2026, 3}) {
		back = append(back, q.String())
	}
	if got := strings.Join(back, " "); got != "2027-Q2 2027-Q1 2026-Q4 2026-Q3" {
		t.Errorf("back to the first: %s", got)
	}
	if got := (Quarter{2027, 1}).QuartersBack(Quarter{2027, 2}); len(got) != 1 {
		t.Errorf("a first in the future gives the present one alone: %v", got)
	}
}

// AC-24
func TestDayEndsIn(t *testing.T) {
	ny := zone(t, "America/New_York")
	for _, c := range []struct {
		at   time.Time
		loc  *time.Location
		want time.Duration
	}{
		{time.Date(2026, 12, 31, 23, 30, 0, 0, time.UTC), zone(t, "Europe/Istanbul"), 21*time.Hour + 30*time.Minute},
		{time.Date(2026, 3, 8, 0, 0, 0, 0, ny), ny, 23 * time.Hour},  // the clock goes forward
		{time.Date(2026, 11, 1, 0, 0, 0, 0, ny), ny, 25 * time.Hour}, // and back
		{time.Date(2026, 6, 1, 23, 59, 59, 0, ny), ny, time.Second},
	} {
		if got := DayEndsIn(c.at, c.loc); got != c.want {
			t.Errorf("%s: %s left, want %s", c.at, got, c.want)
		}
	}
}

func TestStatusSince(t *testing.T) {
	at := func(d int) time.Time { return time.Date(2027, 1, d, 9, 0, 0, 0, time.UTC) }
	changes := []Change{
		{From: StatusDraft, To: StatusDraft, Operation: OpRevise, At: at(2)}, {From: StatusDraft, To: StatusSent, Operation: OpSend, At: at(3)},
		{From: StatusSent, To: StatusRevising, Operation: OpRevise, At: at(4)}, {From: StatusRevising, To: StatusRevising, Operation: OpRevise, At: at(5)},
	}
	for n, want := range []int{1, 1, 3, 4, 4} {
		if got := StatusSince(at(1), changes[:n]); !got.Equal(at(want)) {
			t.Errorf("after %d changes: since %s, want day %d", n, got, want)
		}
	}
}

// 0010/AC-15: the reason of an undone win and of a cancelled job.
func TestReasonBounds(t *testing.T) {
	for in, want := range map[string]string{
		"": CodeRequired, " \n\t": CodeRequired, "\u200b\u2800": CodeRequired, "x": "",
		strings.Repeat("ş", 500): "", " " + strings.Repeat("ş", 500) + "\n": "", strings.Repeat("ş", 501): CodeTooLong, "a\x00": CodeInvalid,
	} {
		if _, code := ReasonOf(in); code != want {
			t.Errorf("%.20q: %q, want %q", in, code, want)
		}
	}
	if got, _ := ReasonOf(" yanlış\nteklif "); got != "yanlış teklif" {
		t.Errorf("stored as %q", got)
	}
}

func TestLastUndo(t *testing.T) {
	if _, ok := LastUndo([]Change{{Operation: OpSend}, {Operation: OpWin}}); ok {
		t.Error("nothing was undone")
	}
	c, ok := LastUndo([]Change{{Version: 1, Operation: OpWin}, {Version: 2, Operation: OpUndo}, {Version: 3, Operation: OpWin}, {Version: 4, Operation: OpUndo}, {Version: 5, Operation: OpRevise}})
	if !ok || c.Version != 4 {
		t.Errorf("%+v %v", c, ok)
	}
}
