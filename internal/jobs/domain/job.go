package domain

import (
	"fmt"
	"time"
)

// JobStatus is the state of a job.
type JobStatus string

// The states. A cancelled job stays cancelled.
const (
	StatusActive    JobStatus = "active"
	StatusCancelled JobStatus = "cancelled"
)

// Operation is a change of a job after its opening.
type Operation string

// The operations.
const (
	OpReplan Operation = "replan"
	OpCancel Operation = "cancel"
)

// Number is the id people see: İŞ-001, and İŞ-1000 after 999.
func Number(seq int) string { return fmt.Sprintf("İŞ-%03d", seq) }

// Job is a job with the number of its plan in force.
type Job struct {
	ID         string
	Seq        int
	CustomerID string
	Title      string
	// The quote it came from and that quote's revision then in force; an empty QuoteID means none.
	QuoteID   string
	QuoteRev  int
	Amount    Money
	Status    JobStatus
	PlanNo    int
	Version   int // how many changes it has been through
	OpenedBy  string
	CreatedAt time.Time
}

// Number is the job's visible id.
func (j Job) Number() string { return Number(j.Seq) }

// Direct reports whether the job came from no quote.
func (j Job) Direct() bool { return j.QuoteID == "" }

// MonthTotal is what the plans of some jobs come to in one month.
type MonthTotal struct {
	Month Month
	Total Money
}

// MonthsShown is how many months the list adds up, the present one included.
const MonthsShown = 6

// ByMonth adds up lines by month, for MonthsShown months from the present one on. A month without a line
// is there with zero.
func ByMonth(present Month, lines []Line) []MonthTotal {
	out := make([]MonthTotal, MonthsShown)
	for i := range out {
		out[i].Month = present + Month(i)
	}
	for _, l := range lines {
		if i := int(l.Month - present); i >= 0 && i < MonthsShown {
			out[i].Total += l.Amount
		}
	}
	return out
}
