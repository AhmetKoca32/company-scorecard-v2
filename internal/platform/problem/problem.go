// Package problem writes RFC 9457 application/problem+json responses.
package problem

import (
	"encoding/json"
	"net/http"
	"strconv"
)

// Body is the JSON shape of a problem response. It never carries internal detail.
type Body struct {
	Type   string `json:"type"`
	Title  string `json:"title"`
	Status int    `json:"status"`
	Detail string `json:"detail,omitempty"`
	// RetryAfterSeconds repeats the Retry-After header for clients that read the body.
	RetryAfterSeconds int `json:"retry_after_seconds,omitempty"`
}

// Write sends a problem response. retryAfter, when positive, sets Retry-After in whole seconds.
func Write(w http.ResponseWriter, status int, slug, title, detail string, retryAfter int) {
	w.Header().Set("Content-Type", "application/problem+json")
	if retryAfter > 0 {
		w.Header().Set("Retry-After", strconv.Itoa(retryAfter))
	}
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(Body{
		Type:              "/problems/" + slug,
		Title:             title,
		Status:            status,
		Detail:            detail,
		RetryAfterSeconds: retryAfter,
	})
}
