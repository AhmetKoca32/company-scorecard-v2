package domain

import (
	"slices"
	"time"
)

// QuoteStatus is the state of a quote.
type QuoteStatus string

// The states. A quote opens as a draft; the last three conclude it. Only a win can be undone.
const (
	StatusDraft     QuoteStatus = "draft"
	StatusSent      QuoteStatus = "sent"
	StatusRevising  QuoteStatus = "revising"
	StatusWon       QuoteStatus = "won"
	StatusLost      QuoteStatus = "lost"
	StatusAbandoned QuoteStatus = "abandoned"
)

// OpenStatuses are the states of a quote that is not concluded: they make up the open pipeline.
var OpenStatuses = []QuoteStatus{StatusDraft, StatusSent, StatusRevising}

// Outcomes are the states that conclude a quote, in the order they are offered.
var Outcomes = []QuoteStatus{StatusWon, StatusLost, StatusAbandoned}

// Operation is what a user does to a quote. Concluding it is named by the outcome.
type Operation string

// The operations.
const (
	OpSend    Operation = "send"
	OpRevise  Operation = "revise"
	OpWin     Operation = Operation(StatusWon)
	OpLose    Operation = Operation(StatusLost)
	OpAbandon Operation = Operation(StatusAbandoned)
	// OpUndo takes a win back: the quote is sent again, as it was. A loss or an abandonment stays.
	OpUndo Operation = "undo"
)

// transitions is the whole table of the life cycle (docs/domain.md BR-1). What is not in it is
// refused; a lost and an abandoned quote have no row.
var transitions = map[QuoteStatus]map[Operation]QuoteStatus{
	StatusDraft:    {OpSend: StatusSent, OpRevise: StatusDraft, OpAbandon: StatusAbandoned},
	StatusSent:     {OpRevise: StatusRevising, OpWin: StatusWon, OpLose: StatusLost, OpAbandon: StatusAbandoned},
	StatusRevising: {OpSend: StatusSent, OpRevise: StatusRevising, OpLose: StatusLost, OpAbandon: StatusAbandoned},
	StatusWon:      {OpUndo: StatusSent},
}

// After returns the state op leads to from s; false when s does not allow op.
func (s QuoteStatus) After(op Operation) (QuoteStatus, bool) {
	to, ok := transitions[s][op]
	return to, ok
}

// Concluded reports whether a quote in this state has left the open pipeline.
func (s QuoteStatus) Concluded() bool { return !slices.Contains(OpenStatuses, s) }

// OutcomesFrom lists the outcomes a quote in state s can be concluded with.
func (s QuoteStatus) OutcomesFrom() []QuoteStatus {
	out := []QuoteStatus{}
	for _, o := range Outcomes {
		if _, ok := s.After(Operation(o)); ok {
			out = append(out, o)
		}
	}
	return out
}

// LossReason says why a quote was lost (docs/domain.md BR-3).
type LossReason string

// The reasons.
const (
	ReasonPrice      LossReason = "price"
	ReasonCompetitor LossReason = "competitor"
	ReasonTiming     LossReason = "timing"
	ReasonOther      LossReason = "other"
)

// MaxNoteLen bounds the note of a revision and of a conclusion, in characters.
const MaxNoteLen = 500

// RevisionFields is what a user enters for a new revision. ValidUntil is a day as YYYY-MM-DD.
type RevisionFields struct {
	Amount     Money
	ValidUntil string
	Note       string
}

// Normalized returns the fields as they are stored.
func (r RevisionFields) Normalized() RevisionFields {
	r.Note = cleanNote(r.Note)
	return r
}

// Validate checks normalized fields against today, the organization's own date (DayOf).
func (r RevisionFields) Validate(today time.Time) error {
	var v ValidationError
	v.add("amount_kurus", checkAmount(r.Amount))
	v.add("valid_until", checkValidUntil(r.ValidUntil, today))
	v.add("note", checkText(r.Note, true, MaxNoteLen))
	return v.orNil()
}

// CloseFields is what a user enters to conclude a quote.
type CloseFields struct {
	Outcome QuoteStatus
	Reason  LossReason // empty when there is none
	Note    string     // empty when there is none
}

// Normalized returns the fields as they are stored.
func (c CloseFields) Normalized() CloseFields {
	c.Note = cleanNote(c.Note)
	return c
}

// Validate checks normalized fields. A reason belongs to a loss only.
func (c CloseFields) Validate() error {
	var v ValidationError
	switch c.Outcome {
	case StatusWon, StatusLost, StatusAbandoned:
	case "":
		v.add("outcome", CodeRequired)
	default:
		v.add("outcome", CodeInvalid)
	}
	v.add("reason", c.checkReason())
	v.add("note", checkText(c.Note, c.Reason == ReasonOther, MaxNoteLen))
	return v.orNil()
}

func (c CloseFields) checkReason() string {
	if c.Outcome != StatusLost {
		if c.Reason != "" {
			return CodeInvalid
		}
		return ""
	}
	switch c.Reason {
	case ReasonPrice, ReasonCompetitor, ReasonTiming, ReasonOther:
		return ""
	case "":
		return CodeRequired
	}
	return CodeInvalid
}

// ReasonOf returns the reason of an undone win or a cancelled job as it is stored, and the code of the
// first rule it breaks, or "".
func ReasonOf(s string) (reason, code string) {
	s = cleanNote(s)
	return s, checkText(s, true, MaxNoteLen)
}

// TitleOf returns a title as it is stored, and the code of the first rule it breaks, or "".
func TitleOf(s string) (title, code string) {
	s = clean(s)
	return s, checkText(s, true, MaxTitleLen)
}

// cleanNote is clean, with a note that shows nothing stored as none.
func cleanNote(s string) string {
	if s = clean(s); blank(s) {
		return ""
	}
	return s
}

// LastUndo is the change that took the quote's last win back; false when there is none. The changes are
// in the order of their versions.
func LastUndo(changes []Change) (Change, bool) {
	for _, c := range slices.Backward(changes) {
		if c.Operation == OpUndo {
			return c, true
		}
	}
	return Change{}, false
}

// Change is one recorded operation on a quote.
type Change struct {
	Version   int // the quote's version after it
	Operation Operation
	From, To  QuoteStatus
	Rev       int // the revision in force after it
	Reason    LossReason
	Note      string // of a conclusion, and the reason of an undone win; a revision's note is the revision's
	ActorID   string
	At        time.Time
}

// StatusSince is when a quote came into its present state: its last change of state, or its opening.
// The changes are in the order of their versions. A revision added to a quote that is being revised already changes no state.
func StatusSince(opened time.Time, changes []Change) time.Time {
	since := opened
	for _, c := range changes {
		if c.From != c.To {
			since = c.At
		}
	}
	return since
}
