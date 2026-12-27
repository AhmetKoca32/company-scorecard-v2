// Package orgtime resolves the time zone an organization's calendar runs on. Every module that turns
// an instant into a date uses it, so the default is written once.
package orgtime

import "time"

// DefaultTimeZone applies to an organization that has none set (docs/conventions.md, Data rules).
const DefaultTimeZone = "Europe/Istanbul"

// LocationOrDefault loads an IANA time zone. An empty name gives the default. A name that cannot be
// used gives the default too, with ok false so the caller can report it. "Local" is such a name: Go
// would load it as the machine's own zone.
func LocationOrDefault(name string) (loc *time.Location, ok bool) {
	if name == "" {
		return defaultLocation(), true
	}
	if name != "Local" {
		if l, err := time.LoadLocation(name); err == nil {
			return l, true
		}
	}
	return defaultLocation(), false
}

func defaultLocation() *time.Location {
	if l, err := time.LoadLocation(DefaultTimeZone); err == nil {
		return l
	}
	// No time zone database at all (cmd/api embeds one). Istanbul has been on UTC+3 since 2016.
	return time.FixedZone(DefaultTimeZone, 3*60*60)
}
