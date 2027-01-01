package infra

import (
	"context"

	"github.com/AhmetKoca32/company-scorecard-v2/internal/jobs/app"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/platform/clock"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/platform/eventlog"
)

// Kinds of the events this module writes.
const (
	EventJobOpened     = "job_opened"
	EventJobReplanned  = "job_replanned"
	EventJobCancelled  = "job_cancelled"
	EventUnknownJobRef = "unknown_job_ref"
)

// Attempts implements app.Attempts on the event log.
type Attempts struct {
	log   *eventlog.Writer
	clock clock.Clock
}

// NewAttempts binds the port.
func NewAttempts(w *eventlog.Writer, c clock.Clock) Attempts { return Attempts{log: w, clock: c} }

// UnknownJob writes who asked for which job id.
func (x Attempts) UnknownJob(ctx context.Context, a app.Actor, jobID string) error {
	return x.log.Append(ctx, eventlog.Entry{OccurredAt: x.clock.Now(), TenantID: a.OrganizationID, ActorID: a.UserID,
		Kind: EventUnknownJobRef, Subject: jobID})
}
