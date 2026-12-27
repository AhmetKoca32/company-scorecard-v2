// Package app holds the scorecard's queries. It only reads (docs/architecture.md, rule 6); what it
// needs of other modules it asks for through its own ports.
package app

import (
	"context"
	"errors"
	"time"
)

// Errors of the queries.
var (
	// ErrViewerUnknown: the session's user is not (or no longer) one of its organization's.
	ErrViewerUnknown = errors.New("scorecard: viewer unknown")
	// ErrForbidden: the viewer's role may not read the scorecard.
	ErrForbidden = errors.New("scorecard: role may not read")
)

// Viewer is who asks. Both ids come from the session, never from the request.
type Viewer struct {
	UserID         string
	OrganizationID string
}

// Header is what the screen's header shows.
type Header struct {
	UserName         string
	Role             string
	OrganizationName string
	TimeZone         string // IANA name as stored, empty when the organization has none
}

// Headers reads the header of a viewer inside the viewer's organization. ErrViewerUnknown when the
// user is not one of the organization's.
type Headers interface {
	Header(ctx context.Context, v Viewer) (Header, error)
}

// OpenQuotes is the value (in kuruş) and the number of an organization's open quotes.
type OpenQuotes struct {
	TotalKurus int64
	Count      int
}

// Pipeline adds up every open quote of an organization, whatever the viewer's role: the scorecard
// shows all four roles the whole organization's figure (spec 0005).
type Pipeline interface {
	OpenQuotes(ctx context.Context, orgID string) (OpenQuotes, error)
}

// Clock is the time source.
type Clock interface{ Now() time.Time }
