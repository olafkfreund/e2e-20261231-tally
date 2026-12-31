// Package tests holds acceptance tests for tally: unit tests of the internal
// packages, integration tests of cli.Run and end-to-end tests of the binary.
package tests

import (
	"math/big"
	"testing"
	"time"

	"tally/internal/filter"
	"tally/internal/logline"
	"tally/internal/report"
)

const (
	acLine200  = `h - - [01/Mar/2027:10:00:00 +0100] "GET /a?x=1 HTTP/1.1" 200 500 "r" "u" 0.250`
	acLine200b = `h - - [01/Mar/2027:10:00:01 +0100] "GET /a HTTP/1.1" 200 100 "r" "u"`
	acLine500  = `h - - [01/Mar/2027:10:00:02 +0100] "POST /b HTTP/1.1" 500 100 "r" "u" 1.500`
)

func mustParse(t *testing.T, line string) logline.Entry {
	t.Helper()
	e, ok := logline.Parse([]byte(line))
	if !ok {
		t.Fatalf("Parse(%q) invalid, want valid", line)
	}
	return e
}

func TestAC3UnitParseValidLine(t *testing.T) {
	e := mustParse(t, acLine200)
	want := time.Date(2027, 3, 1, 9, 0, 0, 0, time.UTC)
	if !e.Time.Equal(want) {
		t.Errorf("Time = %v, want %v", e.Time, want)
	}
	if e.Method != "GET" || e.Path != "/a" || !e.HasPath {
		t.Errorf("method/path = %q %q %v", e.Method, e.Path, e.HasPath)
	}
	if e.Status != 200 || e.Size != 500 || !e.HasSeconds || e.Seconds != 0.25 {
		t.Errorf("got %+v", e)
	}
}

func TestAC3UnitParseVariants(t *testing.T) {
	tests := []struct {
		name    string
		line    string
		path    string
		hasPath bool
		size    uint64
		hasSecs bool
	}{
		{"dash size", `h - - [01/Mar/2027:10:00:00 +0100] "GET /x HTTP/1.0" 304 - "r" "u"`, "/x", true, 0, false},
		{"no request", `h - - [01/Mar/2027:10:00:00 +0100] "-" 400 0 "-" "-"`, "", false, 0, false},
		{"escaped quote", `h - - [01/Mar/2027:10:00:00 +0100] "GET /q\" HTTP/1.1" 200 1 "r \" x" "u a"`, `/q\"`, true, 1, false},
		{"integer seconds", `h - - [01/Mar/2027:10:00:00 +0100] "GET /x HTTP/1.1" 200 1 "r" "u" 2`, "/x", true, 1, true},
		{"two parts", `h - - [01/Mar/2027:10:00:00 +0100] "GET /x" 200 1 "r" "u"`, "", false, 1, false},
	}
	for _, tt := range tests {
		e := mustParse(t, tt.line)
		if e.Path != tt.path || e.HasPath != tt.hasPath || e.Size != tt.size || e.HasSeconds != tt.hasSecs {
			t.Errorf("%s: got %+v", tt.name, e)
		}
	}
}

func TestAC3UnitParseInvalid(t *testing.T) {
	tests := []string{
		"",
		"garbage",
		acLine200 + " extra",
		`h - - [31/Feb/2027:10:00:00 +0100] "GET /a HTTP/1.1" 200 1 "r" "u"`,
		`h - - [01/Mar/2027:10:00:00] "GET /a HTTP/1.1" 200 1 "r" "u"`,
		`h - - [01/Mar/2027:10:00:00 +0100] "GET /a HTTP/1.1" 600 1 "r" "u"`,
		`h - - [01/Mar/2027:10:00:00 +0100] "GET /a HTTP/1.1" 099 1 "r" "u"`,
		`h - - [01/Mar/2027:10:00:00 +0100] "GET /a HTTP/1.1" 200 x "r" "u"`,
		`h - - [01/Mar/2027:10:00:00 +0100] "GET /a HTTP/1.1" 200 1 "r" "u" 1.`,
		`h - - [01/Mar/2027:10:00:00 +0100] "GET /a HTTP/1.1" 200 1 "r" "u" -1`,
		`h  - - [01/Mar/2027:10:00:00 +0100] "GET /a HTTP/1.1" 200 1 "r" "u"`,
		`h - - [01/Mar/2027:10:00:00 +0100] "GET /a HTTP/1.1" 200 1 "r" "u`,
	}
	for _, line := range tests {
		if e, ok := logline.Parse([]byte(line)); ok {
			t.Errorf("Parse(%q) valid (%+v), want invalid", line, e)
		}
	}
}

func TestAC9UnitFilterParse(t *testing.T) {
	a, err := filter.ParseTime("2027-03-01T09:00:00Z")
	if err != nil {
		t.Fatal(err)
	}
	b, err := filter.ParseTime("2027-03-01T10:00:00+01:00")
	if err != nil {
		t.Fatal(err)
	}
	if !a.Equal(b) {
		t.Errorf("%v and %v should be the same instant", a, b)
	}
	if _, err := filter.ParseTime("2027-03-01"); err == nil {
		t.Error("ParseTime accepted a date without time")
	}

	s, err := filter.ParseStatus("4xx,500")
	if err != nil {
		t.Fatal(err)
	}
	for code, want := range map[int]bool{404: true, 499: true, 500: true, 501: false, 200: false} {
		if s.Contains(code) != want {
			t.Errorf("Contains(%d) = %v, want %v", code, !want, want)
		}
	}
	for _, bad := range []string{"", "6xx", "99", "600", "200,,404", "200, 404", "200,"} {
		if _, err := filter.ParseStatus(bad); err == nil {
			t.Errorf("ParseStatus(%q) succeeded, want error", bad)
		}
	}
}

func TestAC9UnitFilterMatch(t *testing.T) {
	e := mustParse(t, acLine200b) // 09:00:01Z, 200
	at := func(s string) time.Time {
		tm, err := filter.ParseTime(s)
		if err != nil {
			t.Fatal(err)
		}
		return tm
	}
	tests := []struct {
		f    filter.Filter
		want bool
	}{
		{filter.Filter{}, true},
		{filter.Filter{Since: at("2027-03-01T09:00:01Z"), HasSince: true}, true},
		{filter.Filter{Since: at("2027-03-01T09:00:02Z"), HasSince: true}, false},
		{filter.Filter{Until: at("2027-03-01T09:00:01Z"), HasUntil: true}, false},
		{filter.Filter{Until: at("2027-03-01T10:00:02+01:00"), HasUntil: true}, true},
	}
	for i, tt := range tests {
		if got := tt.f.Match(e); got != tt.want {
			t.Errorf("case %d: Match = %v, want %v", i, got, tt.want)
		}
	}
}

func TestAC5UnitAggregate(t *testing.T) {
	agg := report.New(10)
	for _, l := range []string{acLine200, acLine200b, acLine500} {
		agg.Add(mustParse(t, l))
	}
	agg.AddInvalid()
	s := agg.Result()
	if s.Requests != 3 || s.Invalid != 1 || s.Bytes != 700 {
		t.Fatalf("got %+v", s)
	}
	if s.Status != [5]uint64{0, 2, 0, 0, 1} || s.ErrorRateBP != 3333 {
		t.Fatalf("status=%v rate=%d", s.Status, s.ErrorRateBP)
	}
	if len(s.TopPaths) != 2 || s.TopPaths[0] != (report.PathStat{Path: "/a", Requests: 2, Bytes: 600}) {
		t.Fatalf("top paths %+v", s.TopPaths)
	}
	if len(s.Largest) != 3 || s.Largest[0].Size != 500 || s.Largest[1].Path != "/a" || s.Largest[2].Path != "/b" {
		t.Fatalf("largest not by size, ties in input order: %+v", s.Largest)
	}
	if len(s.Slowest) != 2 || s.Slowest[0].Seconds != 1.5 {
		t.Fatalf("slowest %+v", s.Slowest)
	}
	if !s.ExceedsErrorRate(big.NewRat(3333, 100)) || s.ExceedsErrorRate(big.NewRat(3334, 100)) {
		t.Error("ExceedsErrorRate must compare the exact rate")
	}
}

func TestAC8UnitAggregateTopLimitAndEmpty(t *testing.T) {
	agg := report.New(1)
	for _, l := range []string{acLine200, acLine200b, acLine500} {
		agg.Add(mustParse(t, l))
	}
	s := agg.Result()
	if len(s.TopPaths) != 1 || len(s.Largest) != 1 || len(s.Slowest) != 1 {
		t.Fatalf("top 1: %+v", s)
	}
	empty := report.New(10).Result()
	if empty.Requests != 0 || empty.ErrorRateBP != 0 || empty.ExceedsErrorRate(big.NewRat(0, 1)) {
		t.Fatalf("empty: %+v", empty)
	}
}
