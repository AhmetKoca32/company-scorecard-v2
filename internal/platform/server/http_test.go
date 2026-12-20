package server

import (
	"net/http"
	"testing"
)

func TestNewHTTPSetsEveryTimeout(t *testing.T) {
	s := NewHTTP(":0", http.NewServeMux())
	for name, d := range map[string]int64{
		"ReadHeaderTimeout": int64(s.ReadHeaderTimeout), "ReadTimeout": int64(s.ReadTimeout),
		"WriteTimeout": int64(s.WriteTimeout), "IdleTimeout": int64(s.IdleTimeout),
	} {
		if d <= 0 {
			t.Errorf("%s must be set: a listener without it can be held open forever", name)
		}
	}
}
