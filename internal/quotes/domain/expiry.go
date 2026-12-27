package domain

import "time"

// ExpiryGroup is one part of a list split by the time left to the last valid day.
type ExpiryGroup string

// The groups, in the order they are shown.
const (
	GroupExpired   ExpiryGroup = "expired"
	GroupWithin7   ExpiryGroup = "within_7"
	Group8To14     ExpiryGroup = "from_8_to_14"
	Group15AndMore ExpiryGroup = "from_15"
)

// ExpiryGroups lists every group in order.
var ExpiryGroups = []ExpiryGroup{GroupExpired, GroupWithin7, Group8To14, Group15AndMore}

// GroupOf places a quote with this many days left. On the last valid day it is 0; the day after, -1.
func GroupOf(daysLeft int) ExpiryGroup {
	switch {
	case daysLeft < 0:
		return GroupExpired
	case daysLeft <= 7:
		return GroupWithin7
	case daysLeft <= 14:
		return Group8To14
	}
	return Group15AndMore
}

// Quote is a quote with its revision in force, as a list row holds it.
type Quote struct {
	ID, Title     string
	Year, Seq     int
	Rev           int
	CustomerID    string
	CustomerTitle string
	Amount        Money
	Status        QuoteStatus
	Version       int // how many changes it has been through
	ResponsibleID string
	ValidUntil    time.Time
	CreatedAt     time.Time
}

// Number is the quote's visible id.
func (q Quote) Number() string { return Number(q.Year, q.Seq) }

// Fields are what the quote was opened with.
func (q Quote) Fields() QuoteFields {
	return QuoteFields{CustomerID: q.CustomerID, Title: q.Title, Amount: q.Amount, ValidUntil: q.ValidUntil.Format(DateLayout)}
}

// GroupTotal is the sum and the number of the quotes in one group.
type GroupTotal struct {
	Group ExpiryGroup
	Total Money
	Count int
}

// Summary is the total of a list and its split. Groups holds every group, empty ones too.
type Summary struct {
	Total  Money
	Count  int
	Groups []GroupTotal
}

// Summarize adds up exactly the quotes it is given: whoever sees a list sees the summary of that list.
func Summarize(quotes []Quote, today time.Time) Summary {
	s := Summary{Groups: make([]GroupTotal, len(ExpiryGroups))}
	index := map[ExpiryGroup]int{}
	for i, g := range ExpiryGroups {
		s.Groups[i].Group = g
		index[g] = i
	}
	for _, q := range quotes {
		g := &s.Groups[index[GroupOf(DaysBetween(today, q.ValidUntil))]]
		g.Total += q.Amount
		g.Count++
		s.Total += q.Amount
		s.Count++
	}
	return s
}
