package idhttp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"
)

func prefixes(t *testing.T, cidrs ...string) []netip.Prefix {
	t.Helper()
	var out []netip.Prefix
	for _, c := range cidrs {
		out = append(out, netip.MustParsePrefix(c))
	}
	return out
}

func TestClientIPFromTrustedProxyOnly(t *testing.T) {
	trusted := prefixes(t, "10.0.0.0/8")
	cases := []struct {
		name, remote, xff, want string
		trusted                 []netip.Prefix
	}{
		{"direct client, no header", "203.0.113.9:5555", "", "203.0.113.9", trusted},
		{"untrusted peer: header ignored", "203.0.113.9:5555", "198.51.100.1", "203.0.113.9", trusted},
		{"trusted proxy: header believed", "10.1.2.3:443", "198.51.100.1", "198.51.100.1", trusted},
		{"spoofed left end is ignored (read from the right)", "10.1.2.3:443", "6.6.6.6, 198.51.100.1", "198.51.100.1", trusted},
		{"several trusted hops are skipped", "10.1.2.3:443", "198.51.100.1, 10.9.9.9, 10.8.8.8", "198.51.100.1", trusted},
		{"every entry trusted: the peer", "10.1.2.3:443", "10.9.9.9", "10.1.2.3", trusted},
		{"unparseable entry falls back to the peer", "10.1.2.3:443", "198.51.100.1, garbage", "10.1.2.3", trusted},
		{"empty trusted list: header never believed", "10.1.2.3:443", "198.51.100.1", "10.1.2.3", nil},
		{"ipv6 collapses to /64", "[2001:db8:1:2:aaaa:bbbb:cccc:dddd]:80", "", "2001:db8:1:2::/64", trusted},
		{"ipv4-mapped ipv6 peer", "[::ffff:203.0.113.9]:80", "", "203.0.113.9", trusted},
		{"unparseable peer", "weird", "", "unknown", trusted},
	}
	for _, c := range cases {
		r := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/", nil)
		r.RemoteAddr = c.remote
		if c.xff != "" {
			r.Header.Set("X-Forwarded-For", c.xff)
		}
		if got := ClientIP(r, c.trusted); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

func TestBearerParsing(t *testing.T) {
	for in, want := range map[string]string{"Bearer abc": "abc", "bearer abc": "abc", "Bearer   abc  ": "abc",
		"": "", "Bearer": "", "Bearer ": "", "Basic abc": "", "abc": ""} {
		r := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/", nil)
		if in != "" {
			r.Header.Set("Authorization", in)
		}
		if got := bearer(r); got != want {
			t.Errorf("%q: got %q want %q", in, got, want)
		}
	}
}
