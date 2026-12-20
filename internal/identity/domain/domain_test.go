package domain

import (
	"errors"
	"strings"
	"testing"
)

func TestValidateEmail(t *testing.T) {
	long := strings.Repeat("a", 243) + "@example.com" // 255 characters
	cases := []struct {
		in string
		ok bool
	}{
		{"ali@example.com", true},
		{"ışık@örnek.com", true},
		{strings.Repeat("a", 242) + "@example.com", true}, // 254 characters
		{long, false},
		{"", false},
		{"no-at-sign", false},
		{"a@b", false},
		{"a b@example.com", false},
		{"Ali <ali@example.com>", false},
		{"ali@example.com\n", false},
		{"@example.com", false},
		{"a@b@c.com", false},   // two at-signs
		{"a,b@x.com", false},   // a list, not an address
		{"a(c)@x.com", false},  // a comment is not part of the local part
		{`"a b"@x.com`, false}, // quoted spaces are refused with the plain space
	}
	for _, c := range cases {
		err := ValidateEmail(c.in)
		if c.ok && err != nil || !c.ok && !errors.Is(err, ErrInvalidEmail) {
			t.Errorf("%q: ok=%v err=%v", c.in, c.ok, err)
		}
	}
}

func TestPasswordPolicies(t *testing.T) {
	if ValidateLoginPassword("") == nil || ValidateLoginPassword(strings.Repeat("x", 129)) == nil {
		t.Fatal("empty and 129-character passwords must be rejected at login")
	}
	if err := ValidateLoginPassword(strings.Repeat("ş", 128)); err != nil {
		t.Fatalf("128 characters (multi-byte) must pass: %v", err)
	}
	if ValidateLoginPassword("short") != nil {
		t.Fatal("login does not judge strength")
	}
	if ValidateNewPassword(strings.Repeat("x", 11)) == nil || ValidateNewPassword(strings.Repeat("x", 129)) == nil {
		t.Fatal("11 and 129 characters must be rejected for a new account")
	}
	if ValidateNewPassword(strings.Repeat("x", 12)) != nil || ValidateNewPassword(strings.Repeat("x", 128)) != nil {
		t.Fatal("12 and 128 characters must pass")
	}
}

func TestParseRole(t *testing.T) {
	for _, r := range Roles {
		if got, err := ParseRole(string(r)); err != nil || got != r {
			t.Errorf("%s: %v %v", r, got, err)
		}
	}
	for _, bad := range []string{"", "admin", "Owner", "OWNER"} {
		if _, err := ParseRole(bad); !errors.Is(err, ErrInvalidRole) {
			t.Errorf("%q should be invalid", bad)
		}
	}
}

func TestValidateName(t *testing.T) {
	long := strings.Repeat("ğ", MaxNameLen)
	cases := []struct {
		in, want string
		ok       bool
	}{
		{"Ayşe Yılmaz", "Ayşe Yılmaz", true},
		{"  Ayşe  ", "Ayşe", true},
		{long, long, true},
		{long + "x", "", false},
		{"", "", false},
		{"   ", "", false},
		{"Ay\x00şe", "", false},
		{"Ayşe\nYılmaz", "", false},
	}
	for _, c := range cases {
		got, err := ValidateName(c.in)
		if (err == nil) != c.ok || got != c.want {
			t.Errorf("ValidateName(%q) = %q, %v; want %q ok=%v", c.in, got, err, c.want, c.ok)
		}
	}
}
