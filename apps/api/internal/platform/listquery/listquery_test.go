package listquery_test

import (
	"net/url"
	"testing"
	"time"

	"github.com/bostud/zapys/apps/api/internal/platform/listquery"
)

func TestParsePage(t *testing.T) {
	cases := []struct {
		query      string
		page, size int
		field      string
	}{
		{"", 1, 20, ""},
		{"page=3&pageSize=50", 3, 50, ""},
		{"pageSize=100", 1, 100, ""},
		{"page=0", 0, 0, "page"},
		{"page=x", 0, 0, "page"},
		{"page=9223372036854775807", 0, 0, "page"},
		{"pageSize=101", 0, 0, "pageSize"},
		{"pageSize=0", 0, 0, "pageSize"},
	}
	for _, tc := range cases {
		v, _ := url.ParseQuery(tc.query)
		p, fields := listquery.ParsePage(v)
		switch {
		case tc.field == "" && (len(fields) != 0 || p.Number != tc.page || p.Size != tc.size):
			t.Errorf("%q = %+v %v", tc.query, p, fields)
		case tc.field != "" && (len(fields) != 1 || fields[0].Field != tc.field || fields[0].Code != "invalid"):
			t.Errorf("%q fields = %v, want %s", tc.query, fields, tc.field)
		}
	}
	if p := (listquery.Page{Number: 3, Size: 20}); p.Offset() != 40 {
		t.Errorf("offset = %d", p.Offset())
	}
}

func TestParseDate(t *testing.T) {
	v := url.Values{"from": {"2026-05-14"}, "bad": {"14.05.2026"}}
	d, fe := listquery.ParseDate(v, "from")
	if fe != nil || d == nil || !d.Equal(time.Date(2026, 5, 14, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("from = %v %v", d, fe)
	}
	if d, fe := listquery.ParseDate(v, "to"); d != nil || fe != nil {
		t.Fatalf("absent = %v %v", d, fe)
	}
	if _, fe := listquery.ParseDate(v, "bad"); fe == nil || fe.Field != "bad" || fe.Code != "invalid" {
		t.Fatalf("bad = %v", fe)
	}
}
