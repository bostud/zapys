// Package domain holds the people model: a person's profile, contacts,
// social links and who referred them (people spec).
package domain

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"
)

// ID identifies a person; OrgID the organization that owns them.
type (
	ID    string
	OrgID string
)

// Platform is the social network a link points to (for its icon).
type Platform string

const (
	Instagram Platform = "instagram"
	Facebook  Platform = "facebook"
	Telegram  Platform = "telegram"
	TikTok    Platform = "tiktok"
	Viber     Platform = "viber"
	Other     Platform = "other"
)

const (
	maxNameRunes = 200
	maxLinks     = 10
	maxLinkLen   = 2048
)

var ErrNotFound = errors.New("person not found")

// SocialLink is a validated http(s) link with its detected platform.
type SocialLink struct {
	URL      string
	Platform Platform
}

// Profile is a person's validated, editable data.
type Profile struct {
	FullName string
	// Phone is E.164 ("+380671234567") or empty.
	Phone      string
	Links      []SocialLink
	ReferredBy *ID
}

// Person is a stored person.
type Person struct {
	ID  ID
	Org OrgID
	Profile
	ArchivedAt *time.Time
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

func (p Person) Archived() bool { return p.ArchivedAt != nil }

// Ref is how other records show a person.
type Ref struct {
	ID       ID
	FullName string
	Archived bool
}

// Draft is unvalidated input for a profile.
type Draft struct {
	FullName   string
	Phone      string // any international format; empty = none
	Links      []string
	ReferredBy *ID
}

// DraftOf turns a stored profile back into input, for partial updates.
func DraftOf(p Profile) Draft {
	links := make([]string, len(p.Links))
	for i, l := range p.Links {
		links[i] = l.URL
	}
	return Draft{FullName: p.FullName, Phone: p.Phone, Links: links, ReferredBy: p.ReferredBy}
}

// FieldError names an invalid input field and a stable reason code.
type FieldError struct{ Field, Code string }

// ValidationError lists every invalid field of an input.
type ValidationError struct{ Fields []FieldError }

func (e *ValidationError) Error() string {
	parts := make([]string, len(e.Fields))
	for i, f := range e.Fields {
		parts[i] = f.Field + ": " + f.Code
	}
	return "invalid person: " + strings.Join(parts, ", ")
}

// Invalid returns a ValidationError for one field.
func Invalid(field, code string) error {
	return &ValidationError{Fields: []FieldError{{Field: field, Code: code}}}
}

// Validate checks the draft. normalizePhone turns an international number
// into E.164 and reports whether it is a valid number (a port: the domain
// does not parse phone numbers itself).
func (d Draft) Validate(normalizePhone func(string) (string, bool)) (Profile, error) {
	var fields []FieldError
	add := func(field, code string) { fields = append(fields, FieldError{Field: field, Code: code}) }

	p := Profile{FullName: strings.TrimSpace(d.FullName), ReferredBy: d.ReferredBy}
	switch {
	case p.FullName == "":
		add("fullName", "required")
	case utf8.RuneCountInString(p.FullName) > maxNameRunes:
		add("fullName", "too_long")
	}

	if raw := strings.TrimSpace(d.Phone); raw != "" {
		if e164, ok := normalizePhone(raw); ok {
			p.Phone = e164
		} else {
			add("phone", "invalid")
		}
	}

	if len(d.Links) > maxLinks {
		add("links", "too_many")
	} else {
		for i, raw := range d.Links {
			link, code := parseLink(strings.TrimSpace(raw))
			if code != "" {
				add(fmt.Sprintf("links.%d", i), code)
				continue
			}
			p.Links = append(p.Links, link)
		}
	}

	if len(fields) > 0 {
		return Profile{}, &ValidationError{Fields: fields}
	}
	return p, nil
}

// CheckReferral rejects a person referring themselves. Whether the referrer
// exists in the same organization is checked by the use case.
func CheckReferral(self ID, ref *ID) error {
	if ref != nil && *ref == self {
		return Invalid("referredById", "self")
	}
	return nil
}

func parseLink(raw string) (SocialLink, string) {
	if len(raw) > maxLinkLen {
		return SocialLink{}, "too_long"
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
		return SocialLink{}, "invalid"
	}
	return SocialLink{URL: raw, Platform: platformOf(u.Hostname())}, ""
}

var platformDomains = map[Platform][]string{
	Instagram: {"instagram.com", "instagr.am"},
	Facebook:  {"facebook.com", "fb.com", "fb.me"},
	Telegram:  {"t.me", "telegram.me", "telegram.org"},
	TikTok:    {"tiktok.com"},
	Viber:     {"viber.com", "viber.me"},
}

func platformOf(host string) Platform {
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	for platform, domains := range platformDomains {
		for _, d := range domains {
			if host == d || strings.HasSuffix(host, "."+d) {
				return platform
			}
		}
	}
	return Other
}
