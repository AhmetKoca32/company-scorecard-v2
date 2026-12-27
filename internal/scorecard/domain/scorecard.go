package domain

// OpenQuotes is the value (in kuruş) and the number of the open quotes; the number is never 0.
type OpenQuotes struct {
	TotalKurus int64
	Count      int
}

// Heroes are the four headline figures in kuruş, net of VAT. nil means "no data", which is not zero.
type Heroes struct {
	QuarterTarget *int64 // target against actual of the quarter
	OpenQuotes    *OpenQuotes
	MonthNet      *int64 // income minus expense of the month
	Overdue       *int64 // overdue collections
}

// Scorecard is what the screen shows for one period. The sections have no entries yet: the slices
// that bring targets, quotes, jobs and expenses fill them and give the entries their shape.
type Scorecard struct {
	Period             Period
	Heroes             Heroes
	TargetChart        []struct{}
	OverdueCollections []struct{}
	ExpenseBreakdown   []struct{}
}

// Empty is the scorecard of an organization with no data.
func Empty(p Period) Scorecard {
	return Scorecard{Period: p, TargetChart: []struct{}{}, OverdueCollections: []struct{}{}, ExpenseBreakdown: []struct{}{}}
}
