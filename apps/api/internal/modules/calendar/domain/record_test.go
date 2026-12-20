package domain_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/bostud/zapys/apps/api/internal/modules/calendar/domain"
)

func fields(t *testing.T, err error) map[string]string {
	t.Helper()
	var ve *domain.ValidationError
	if !errors.As(err, &ve) {
		t.Fatalf("err = %v, want ValidationError", err)
	}
	out := map[string]string{}
	for _, f := range ve.Fields {
		out[f.Field] = f.Code
	}
	return out
}

var start = time.Date(2026, 5, 14, 7, 0, 0, 0, time.UTC)

func valid() domain.Draft {
	return domain.Draft{PersonID: "p1", ServiceID: "s1", StartsAt: start, Duration: 90, Price: 60000, Note: " тонкі нігті "}
}

func TestDraft_Valid(t *testing.T) {
	d, err := valid().Validate()
	if err != nil {
		t.Fatal(err)
	}
	if d.Note != "тонкі нігті" || d.Duration != 90 || d.Price != 60000 || !d.StartsAt.Equal(start) {
		t.Fatalf("details = %+v", d)
	}
}

func TestDraft_Invalid(t *testing.T) {
	cases := []struct {
		name   string
		change func(*domain.Draft)
		field  string
		code   string
	}{
		{"no person", func(d *domain.Draft) { d.PersonID = "" }, "personId", "required"},
		{"no service", func(d *domain.Draft) { d.ServiceID = "" }, "serviceId", "required"},
		{"no start", func(d *domain.Draft) { d.StartsAt = time.Time{} }, "startsAt", "required"},
		{"duration not a multiple of 5", func(d *domain.Draft) { d.Duration = 7 }, "durationMinutes", "invalid"},
		{"duration too short", func(d *domain.Draft) { d.Duration = 0 }, "durationMinutes", "invalid"},
		{"duration too long", func(d *domain.Draft) { d.Duration = 725 }, "durationMinutes", "invalid"},
		{"negative price", func(d *domain.Draft) { d.Price = -1 }, "price", "negative"},
		{"long note", func(d *domain.Draft) { d.Note = strings.Repeat("я", 501) }, "note", "too_long"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d := valid()
			tc.change(&d)
			_, err := d.Validate()
			if got := fields(t, err)[tc.field]; got != tc.code {
				t.Fatalf("%s = %q, want %q", tc.field, got, tc.code)
			}
		})
	}
}

func TestDraft_Limits(t *testing.T) {
	for _, minutes := range []int{5, 720} {
		d := valid()
		d.Duration = minutes
		if _, err := d.Validate(); err != nil {
			t.Errorf("duration %d: %v", minutes, err)
		}
	}
	d := valid()
	d.Note, d.Price = strings.Repeat("я", 500), 0
	if _, err := d.Validate(); err != nil {
		t.Errorf("500-rune note, zero price: %v", err)
	}
}

func TestRecord_StatusTransitions(t *testing.T) {
	r := domain.Record{Status: domain.Scheduled}
	cancelled, err := r.Cancel()
	if err != nil || cancelled.Status != domain.Cancelled {
		t.Fatalf("cancel = %v %v", cancelled.Status, err)
	}
	if _, err := cancelled.Cancel(); !errors.Is(err, domain.ErrStatus) {
		t.Fatalf("cancel twice = %v", err)
	}
	restored, err := cancelled.Restore()
	if err != nil || restored.Status != domain.Scheduled {
		t.Fatalf("restore = %v %v", restored.Status, err)
	}
	if _, err := restored.Restore(); !errors.Is(err, domain.ErrStatus) {
		t.Fatalf("restore scheduled = %v", err)
	}
}

func TestRecord_IsVisit(t *testing.T) {
	now := start
	cases := []struct {
		name  string
		r     domain.Record
		visit bool
	}{
		{"started in the past", domain.Record{Status: domain.Scheduled, Details: domain.Details{StartsAt: now.Add(-time.Hour)}}, true},
		{"starts right now", domain.Record{Status: domain.Scheduled, Details: domain.Details{StartsAt: now}}, true},
		{"in the future", domain.Record{Status: domain.Scheduled, Details: domain.Details{StartsAt: now.Add(time.Minute)}}, false},
		{"cancelled in the past", domain.Record{Status: domain.Cancelled, Details: domain.Details{StartsAt: now.Add(-time.Hour)}}, false},
	}
	for _, tc := range cases {
		if got := tc.r.IsVisit(now); got != tc.visit {
			t.Errorf("%s: IsVisit = %v", tc.name, got)
		}
	}
}

func TestRecord_End(t *testing.T) {
	r := domain.Record{Details: domain.Details{StartsAt: start, Duration: 90}}
	if want := start.Add(90 * time.Minute); !r.EndsAt().Equal(want) {
		t.Fatalf("ends at %v", r.EndsAt())
	}
}

// calendar-summary spec «Завершений і майбутній запис»: finished once its end
// has passed; a record in progress is still upcoming.
func TestRecord_IsFinished(t *testing.T) {
	at := time.Date(2026, 5, 13, 10, 0, 0, 0, time.UTC)
	rec := func(s domain.Status) domain.Record {
		return domain.Record{Status: s, Details: domain.Details{StartsAt: at, Duration: 60}}
	}
	cases := []struct {
		name     string
		r        domain.Record
		now      time.Time
		finished bool
	}{
		{"in progress", rec(domain.Scheduled), at.Add(30 * time.Minute), false},
		{"just ended", rec(domain.Scheduled), at.Add(time.Hour), true},
		{"not started", rec(domain.Scheduled), at.Add(-time.Minute), false},
		{"cancelled after its end", rec(domain.Cancelled), at.Add(2 * time.Hour), false},
	}
	for _, tc := range cases {
		if got := tc.r.IsFinished(tc.now); got != tc.finished {
			t.Errorf("%s: IsFinished = %v", tc.name, got)
		}
	}
}
