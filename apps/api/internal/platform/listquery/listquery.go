// Package listquery reads the query parameters shared by list endpoints:
// numbered pages (?page=&pageSize=) and calendar dates (?from=&to=).
package listquery

import (
	"net/url"
	"strconv"
	"time"

	"github.com/bostud/zapys/apps/api/internal/platform/httpjson"
)

const (
	DefaultPageSize = 20
	MaxPageSize     = 100
	// maxPage keeps offsets far from overflowing.
	maxPage = 1_000_000
)

// Page is a numbered page, counted from 1.
type Page struct{ Number, Size int }

// Offset is how many rows come before the page.
func (p Page) Offset() int { return (p.Number - 1) * p.Size }

// ParsePage reads page (1 by default) and pageSize (20 by default, at most 100).
func ParsePage(v url.Values) (Page, []httpjson.FieldError) {
	var fields []httpjson.FieldError
	read := func(name string, def, limit int) int {
		s := v.Get(name)
		if s == "" {
			return def
		}
		n, err := strconv.Atoi(s)
		if err != nil || n < 1 || n > limit {
			fields = append(fields, httpjson.FieldError{Field: name, Code: "invalid"})
		}
		return n
	}
	p := Page{Number: read("page", 1, maxPage), Size: read("pageSize", DefaultPageSize, MaxPageSize)}
	return p, fields
}

// ParseDate reads a YYYY-MM-DD parameter as midnight UTC; nil if absent.
func ParseDate(v url.Values, name string) (*time.Time, *httpjson.FieldError) {
	s := v.Get(name)
	if s == "" {
		return nil, nil
	}
	d, err := time.Parse(time.DateOnly, s)
	if err != nil {
		return nil, &httpjson.FieldError{Field: name, Code: "invalid"}
	}
	return &d, nil
}
