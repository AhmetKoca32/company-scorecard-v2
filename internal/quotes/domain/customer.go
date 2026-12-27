package domain

import (
	"net/mail"
	"slices"
	"strings"
)

// Limits of a customer card, in characters (migration 0004 enforces the same).
const (
	MaxTitleLen   = 200
	MaxContactLen = 200
	MaxEmailLen   = 254
	MaxPhoneLen   = 50
	MaxTags       = 10
	MaxTagLen     = 30
)

// CustomerFields is what a user enters on a customer card. Only Title is required.
type CustomerFields struct {
	Title, ContactName, Email, Phone string
	Tags                             []string
}

// Customer is a stored card.
type Customer struct {
	ID string
	CustomerFields
}

// Normalized returns the fields as they are stored: cleaned and trimmed, without empty or repeated tags.
func (c CustomerFields) Normalized() CustomerFields {
	tags := []string{}
	for _, t := range c.Tags {
		if t = clean(t); !blank(t) && !slices.Contains(tags, t) {
			tags = append(tags, t)
		}
	}
	return CustomerFields{Title: clean(c.Title), ContactName: clean(c.ContactName), Email: clean(c.Email), Phone: clean(c.Phone), Tags: tags}
}

// Equal reports whether two normalized cards hold the same content.
func (c CustomerFields) Equal(o CustomerFields) bool {
	return c.Title == o.Title && c.ContactName == o.ContactName && c.Email == o.Email && c.Phone == o.Phone && slices.Equal(c.Tags, o.Tags)
}

// Validate checks normalized fields and returns a ValidationError with every refused one.
func (c CustomerFields) Validate() error {
	var v ValidationError
	v.add("title", checkText(c.Title, true, MaxTitleLen))
	v.add("contact_name", checkText(c.ContactName, false, MaxContactLen))
	v.add("phone", checkText(c.Phone, false, MaxPhoneLen))
	v.add("email", checkEmail(c.Email))
	v.add("tags", checkTags(c.Tags))
	return v.orNil()
}

func checkEmail(s string) string {
	if code := checkText(s, false, MaxEmailLen); code != "" || s == "" {
		return code
	}
	a, err := mail.ParseAddress(s)
	if err != nil || a.Address != s || a.Name != "" {
		return CodeInvalid // "Ayşe <a@b.com>" parses but is not an address
	}
	if host := s[strings.LastIndex(s, "@")+1:]; !strings.Contains(host, ".") {
		return CodeInvalid
	}
	return ""
}

func checkTags(tags []string) string {
	if len(tags) > MaxTags {
		return CodeTooLong
	}
	for _, t := range tags {
		if code := checkText(t, true, MaxTagLen); code != "" {
			return code
		}
	}
	return ""
}
