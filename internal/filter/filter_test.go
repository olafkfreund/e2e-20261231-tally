package filter

import (
	"testing"
	"time"

	"tally/internal/logline"
)

func mustTime(t *testing.T, s string) time.Time {
	t.Helper()
	tm, err := ParseTime(s)
	if err != nil {
		t.Fatalf("ParseTime(%q): %v", s, err)
	}
	return tm
}

func entryAt(t *testing.T, s string, status int) logline.Entry {
	t.Helper()
	return logline.Entry{Time: mustTime(t, s), Status: status}
}

func TestParseTime(t *testing.T) {
	a := mustTime(t, "2027-03-01T09:00:00Z")
	b := mustTime(t, "2027-03-01T10:00:00+01:00")
	if !a.Equal(b) {
		t.Errorf("10:00+01:00 and 09:00Z should be the same instant: %v vs %v", a, b)
	}
	for _, s := range []string{"", "2027-03-01", "2027-03-01 09:00:00Z", "2027-03-01T09:00:00", "abc", "01/Mar/2027:09:00:00 +0000"} {
		if _, err := ParseTime(s); err == nil {
			t.Errorf("ParseTime(%q): want error", s)
		}
	}
}

func TestZeroFilterMatchesEverything(t *testing.T) {
	var f Filter
	for _, e := range []logline.Entry{{}, {Status: 200}, entryAt(t, "1999-12-31T23:59:59Z", 599)} {
		if !f.Match(e) {
			t.Errorf("zero Filter rejected %+v", e)
		}
	}
}

func TestSinceUntilBoundaries(t *testing.T) {
	f := Filter{
		Since: mustTime(t, "2027-03-01T09:00:00Z"), HasSince: true,
		Until: mustTime(t, "2027-03-01T10:00:00Z"), HasUntil: true,
	}
	tests := []struct {
		at   string
		want bool
	}{
		{"2027-03-01T08:59:59Z", false},
		{"2027-03-01T09:00:00Z", true},      // since is inclusive
		{"2027-03-01T10:00:00+01:00", true}, // same instant as since
		{"2027-03-01T09:59:59Z", true},
		{"2027-03-01T10:00:00Z", false},      // until is exclusive
		{"2027-03-01T11:00:00+01:00", false}, // same instant as until
		{"2027-03-01T10:59:59+01:00", true},
		{"2027-03-01T10:00:01Z", false},
	}
	for _, tc := range tests {
		if got := f.Match(entryAt(t, tc.at, 200)); got != tc.want {
			t.Errorf("Match(%s) = %v, want %v", tc.at, got, tc.want)
		}
	}
}

func TestSinceWithOffset(t *testing.T) {
	f := Filter{Since: mustTime(t, "2027-03-01T10:00:00+01:00"), HasSince: true}
	if !f.Match(entryAt(t, "2027-03-01T09:00:00Z", 200)) {
		t.Error("entry at since instant in another offset should match")
	}
	if f.Match(entryAt(t, "2027-03-01T08:59:59Z", 200)) {
		t.Error("entry before since should not match")
	}
}

func TestUntilAtZeroTime(t *testing.T) {
	f := Filter{Until: time.Time{}, HasUntil: true}
	if f.Match(entryAt(t, "2027-03-01T09:00:00Z", 200)) {
		t.Error("until set to the zero time should exclude later entries")
	}
}

func TestParseStatusCodes(t *testing.T) {
	set, err := ParseStatus("200,404,599,100")
	if err != nil {
		t.Fatal(err)
	}
	for code := 0; code <= 700; code++ {
		want := code == 100 || code == 200 || code == 404 || code == 599
		if got := set.Contains(code); got != want {
			t.Errorf("Contains(%d) = %v, want %v", code, got, want)
		}
	}
}

func TestParseStatusClasses(t *testing.T) {
	set, err := ParseStatus("1xx,5xx")
	if err != nil {
		t.Fatal(err)
	}
	for code := 0; code <= 700; code++ {
		want := (code >= 100 && code <= 199) || (code >= 500 && code <= 599)
		if got := set.Contains(code); got != want {
			t.Errorf("Contains(%d) = %v, want %v", code, got, want)
		}
	}
}

func TestParseStatusMixed(t *testing.T) {
	set, err := ParseStatus("2xx,404,2xx,200")
	if err != nil {
		t.Fatal(err)
	}
	for code := 0; code <= 700; code++ {
		want := (code >= 200 && code <= 299) || code == 404
		if got := set.Contains(code); got != want {
			t.Errorf("Contains(%d) = %v, want %v", code, got, want)
		}
	}
}

func TestParseStatusRejected(t *testing.T) {
	for _, s := range []string{
		"", "2XX", "2Xx", "6xx", "0xx", "099", "600", "200,,404", "200, 404", " 200",
		"200,", ",200", "abc", "20", "2000", "+20", "-20", "2x0", "x00", "1xx,6xx", "２００",
	} {
		if _, err := ParseStatus(s); err == nil {
			t.Errorf("ParseStatus(%q): want error", s)
		}
	}
}

func TestStatusFilter(t *testing.T) {
	set, err := ParseStatus("404,5xx")
	if err != nil {
		t.Fatal(err)
	}
	f := Filter{Status: set, HasStatus: true}
	for status, want := range map[int]bool{200: false, 404: true, 403: false, 500: true, 503: true, 599: true} {
		if got := f.Match(logline.Entry{Status: status}); got != want {
			t.Errorf("Match(status %d) = %v, want %v", status, got, want)
		}
	}
}

func TestFiltersCombine(t *testing.T) {
	set, err := ParseStatus("2xx")
	if err != nil {
		t.Fatal(err)
	}
	f := Filter{
		Since: mustTime(t, "2027-03-01T09:00:00Z"), HasSince: true,
		Until: mustTime(t, "2027-03-01T10:00:00Z"), HasUntil: true,
		Status: set, HasStatus: true,
	}
	tests := []struct {
		at     string
		status int
		want   bool
	}{
		{"2027-03-01T09:30:00Z", 200, true},
		{"2027-03-01T09:30:00Z", 500, false},
		{"2027-03-01T08:30:00Z", 200, false},
		{"2027-03-01T10:30:00Z", 200, false},
	}
	for _, tc := range tests {
		if got := f.Match(entryAt(t, tc.at, tc.status)); got != tc.want {
			t.Errorf("Match(%s, %d) = %v, want %v", tc.at, tc.status, got, tc.want)
		}
	}
}
