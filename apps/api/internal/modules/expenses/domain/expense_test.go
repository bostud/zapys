package domain_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/bostud/zapys/apps/api/internal/modules/expenses/domain"
)

func day(d int) time.Time { return time.Date(2026, 5, d, 0, 0, 0, 0, time.UTC) }

func TestValidate(t *testing.T) {
	ok := domain.Draft{SpentOn: day(10), Amount: 125050, Purpose: "  Оренда кабінету "}
	got, err := ok.Validate(day(14))
	if err != nil || got.Purpose != "Оренда кабінету" || got.Amount != 125050 || !got.SpentOn.Equal(day(10)) {
		t.Fatalf("valid = %+v %v", got, err)
	}
	cases := []struct {
		name        string
		change      func(*domain.Draft)
		field, code string
	}{
		{"zero amount", func(d *domain.Draft) { d.Amount = 0 }, "amount", "not_positive"},
		{"negative amount", func(d *domain.Draft) { d.Amount = -1 }, "amount", "not_positive"},
		{"blank purpose", func(d *domain.Draft) { d.Purpose = "   " }, "purpose", "required"},
		{"long purpose", func(d *domain.Draft) { d.Purpose = strings.Repeat("ї", 201) }, "purpose", "too_long"},
		{"no date", func(d *domain.Draft) { d.SpentOn = time.Time{} }, "spentOn", "required"},
		{"tomorrow", func(d *domain.Draft) { d.SpentOn = day(15) }, "spentOn", "future"},
	}
	for _, tc := range cases {
		d := ok
		tc.change(&d)
		_, err := d.Validate(day(14))
		var ve *domain.ValidationError
		if !errors.As(err, &ve) || len(ve.Fields) != 1 || ve.Fields[0] != (domain.FieldError{Field: tc.field, Code: tc.code}) {
			t.Errorf("%s: err = %v", tc.name, err)
		}
	}
	d := ok
	d.SpentOn, d.Purpose = day(14), strings.Repeat("ї", 200)
	if _, err := d.Validate(day(14)); err != nil {
		t.Errorf("today and 200 characters: %v", err)
	}
}

// «Дата за замовчуванням»: 22:30 UTC is already the next day in Kyiv.
func TestToday(t *testing.T) {
	kyiv, _ := time.LoadLocation("Europe/Kyiv")
	now := time.Date(2026, 5, 13, 22, 30, 0, 0, time.UTC)
	if got := domain.Today(now, kyiv); !got.Equal(day(14)) {
		t.Fatalf("today = %v", got)
	}
}

func TestFilterValidate(t *testing.T) {
	d := func(n int) *time.Time { v := day(n); return &v }
	m := func(n int64) *int64 { return &n }
	for _, f := range []domain.Filter{{}, {From: d(10), To: d(10)}, {From: d(10)}, {To: d(1)}, {Min: m(5), Max: m(5)}, {Min: m(5)}} {
		if err := f.Validate(); err != nil {
			t.Errorf("%+v: %v", f, err)
		}
	}
	err := domain.Filter{From: d(12), To: d(10), Min: m(500), Max: m(100)}.Validate()
	var ve *domain.ValidationError
	if !errors.As(err, &ve) || len(ve.Fields) != 2 || ve.Fields[0].Field != "from" || ve.Fields[1].Field != "minAmount" {
		t.Fatalf("mixed up bounds = %v", err)
	}
}
