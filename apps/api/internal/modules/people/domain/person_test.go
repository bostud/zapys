package domain_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/bostud/zapys/apps/api/internal/modules/people/domain"
)

// fakePhone accepts "+380671234567"-like input after stripping separators.
func fakePhone(raw string) (string, bool) {
	r := strings.NewReplacer(" ", "", "(", "", ")", "", "-", "")
	p := r.Replace(raw)
	if strings.HasPrefix(p, "+380") && len(p) == 13 {
		return p, true
	}
	return "", false
}

func fields(t *testing.T, err error) map[string]string {
	t.Helper()
	var ve *domain.ValidationError
	if !errors.As(err, &ve) {
		t.Fatalf("want ValidationError, got %v", err)
	}
	out := map[string]string{}
	for _, f := range ve.Fields {
		out[f.Field] = f.Code
	}
	return out
}

func TestDraft_Valid(t *testing.T) {
	ref := domain.ID("p-olena")
	p, err := domain.Draft{
		FullName:   "  Ірина Бойко ",
		Phone:      "+380 (67) 123-45-67",
		Links:      []string{"https://instagram.com/irina.b", " https://t.me/irina "},
		ReferredBy: &ref,
	}.Validate(fakePhone)
	if err != nil {
		t.Fatal(err)
	}
	if p.FullName != "Ірина Бойко" || p.Phone != "+380671234567" || *p.ReferredBy != ref {
		t.Fatalf("profile = %+v", p)
	}
	want := []domain.SocialLink{
		{URL: "https://instagram.com/irina.b", Platform: domain.Instagram},
		{URL: "https://t.me/irina", Platform: domain.Telegram},
	}
	if fmt.Sprint(p.Links) != fmt.Sprint(want) {
		t.Fatalf("links = %v", p.Links)
	}
}

func TestDraft_OnlyName(t *testing.T) {
	p, err := domain.Draft{FullName: "Олена Коваль"}.Validate(fakePhone)
	if err != nil || p.Phone != "" || len(p.Links) != 0 || p.ReferredBy != nil {
		t.Fatalf("p = %+v, err = %v", p, err)
	}
}

func TestDraft_Invalid(t *testing.T) {
	cases := map[string]struct {
		d    domain.Draft
		want map[string]string
	}{
		"blank name": {domain.Draft{FullName: "  "}, map[string]string{"fullName": "required"}},
		"long name":  {domain.Draft{FullName: strings.Repeat("я", 201)}, map[string]string{"fullName": "too_long"}},
		"bad phone":  {domain.Draft{FullName: "А", Phone: "+380 12"}, map[string]string{"phone": "invalid"}},
		"javascript": {domain.Draft{FullName: "А", Links: []string{"https://ok.example", "javascript:alert(1)"}}, map[string]string{"links.1": "invalid"}},
		"ftp":        {domain.Draft{FullName: "А", Links: []string{"ftp://example.com/x"}}, map[string]string{"links.0": "invalid"}},
		"no host":    {domain.Draft{FullName: "А", Links: []string{"https://"}}, map[string]string{"links.0": "invalid"}},
		"too many":   {domain.Draft{FullName: "А", Links: strings.Split(strings.Repeat("https://a.example,", 11)[:len(strings.Repeat("https://a.example,", 11))-1], ",")}, map[string]string{"links": "too_many"}},
		"long link":  {domain.Draft{FullName: "А", Links: []string{"https://a.example/" + strings.Repeat("x", 2048)}}, map[string]string{"links.0": "too_long"}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := tc.d.Validate(fakePhone)
			got := fields(t, err)
			if fmt.Sprint(got) != fmt.Sprint(tc.want) {
				t.Fatalf("fields = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestTenLinksAreAllowed(t *testing.T) {
	links := make([]string, 10)
	for i := range links {
		links[i] = fmt.Sprintf("https://example.com/%d", i)
	}
	if _, err := (domain.Draft{FullName: "А", Links: links}).Validate(fakePhone); err != nil {
		t.Fatal(err)
	}
}

func TestPlatformOf(t *testing.T) {
	cases := map[string]domain.Platform{
		"https://instagram.com/olena.k":       domain.Instagram,
		"https://www.instagram.com/olena.k":   domain.Instagram,
		"https://facebook.com/olena":          domain.Facebook,
		"https://m.facebook.com/olena":        domain.Facebook,
		"https://fb.com/olena":                domain.Facebook,
		"https://t.me/olena":                  domain.Telegram,
		"https://www.tiktok.com/@olena":       domain.TikTok,
		"https://invite.viber.com/?g2=AQ":     domain.Viber,
		"https://notinstagram.com/olena":      domain.Other,
		"https://instagram.com.evil.example/": domain.Other,
		"http://example.com":                  domain.Other,
	}
	for raw, want := range cases {
		p, err := domain.Draft{FullName: "А", Links: []string{raw}}.Validate(fakePhone)
		if err != nil {
			t.Fatalf("%s: %v", raw, err)
		}
		if p.Links[0].Platform != want {
			t.Errorf("%s: platform = %s, want %s", raw, p.Links[0].Platform, want)
		}
	}
}

func TestCheckReferral(t *testing.T) {
	self := domain.ID("p1")
	other := domain.ID("p2")
	if err := domain.CheckReferral(self, &other); err != nil {
		t.Fatal(err)
	}
	if err := domain.CheckReferral(self, nil); err != nil {
		t.Fatal(err)
	}
	if f := fields(t, domain.CheckReferral(self, &self)); f["referredById"] != "self" {
		t.Fatalf("fields = %v", f)
	}
}
