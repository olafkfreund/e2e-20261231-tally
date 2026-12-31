// Package filter selects access log entries by time range and status.
//
// The --since and --until values are RFC 3339 times compared as instants:
// since is inclusive and until is exclusive. The --status value is a
// comma-separated list of codes (100 to 599) and classes (1xx to 5xx); an
// entry matches when its status is any of them. All set filters must match.
package filter

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"tally/internal/logline"
)

// minStatus and maxStatus bound the status codes accepted by ParseStatus.
const (
	minStatus = 100
	maxStatus = 599
)

// StatusSet is the set of status codes selected by --status.
// The zero StatusSet contains no codes.
type StatusSet [maxStatus + 1]bool

// Contains reports whether code is in the set.
func (s *StatusSet) Contains(code int) bool {
	return code >= 0 && code < len(s) && s[code]
}

// Filter decides which valid entries are counted. The zero Filter matches
// every entry.
type Filter struct {
	Since     time.Time
	HasSince  bool
	Until     time.Time
	HasUntil  bool
	Status    StatusSet
	HasStatus bool
}

// Match reports whether e passes every filter that is set.
func (f *Filter) Match(e logline.Entry) bool {
	if f.HasSince && e.Time.Before(f.Since) {
		return false
	}
	if f.HasUntil && !e.Time.Before(f.Until) {
		return false
	}
	if f.HasStatus && !f.Status.Contains(e.Status) {
		return false
	}
	return true
}

// ParseTime parses an RFC 3339 time such as 2027-03-01T09:00:00Z or
// 2027-03-01T10:00:00+01:00.
func ParseTime(s string) (time.Time, error) {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return time.Time{}, fmt.Errorf("invalid time %q: want RFC 3339, such as 2027-03-01T09:00:00Z", s)
	}
	return t, nil
}

// ParseStatus parses a comma-separated list of status codes (100 to 599) and
// classes (1xx to 5xx) without spaces or empty items.
func ParseStatus(s string) (StatusSet, error) {
	var set StatusSet
	if s == "" {
		return set, errors.New("invalid status: empty value")
	}
	for _, item := range strings.Split(s, ",") {
		if err := addStatusItem(&set, item); err != nil {
			return StatusSet{}, err
		}
	}
	return set, nil
}

// addStatusItem adds the codes named by one --status item to set.
func addStatusItem(set *StatusSet, item string) error {
	bad := fmt.Errorf("invalid status %q: want a code 100 to 599 or a class 1xx to 5xx", item)
	if len(item) != 3 || item[0] < '1' || item[0] > '5' {
		return bad
	}
	first := int(item[0] - '0')
	if item[1:] == "xx" {
		for code := first * 100; code < first*100+100; code++ {
			set[code] = true
		}
		return nil
	}
	if !isDigit(item[1]) || !isDigit(item[2]) {
		return bad
	}
	code := first*100 + int(item[1]-'0')*10 + int(item[2]-'0')
	if code < minStatus || code > maxStatus {
		return bad
	}
	set[code] = true
	return nil
}

// isDigit reports whether c is an ASCII decimal digit.
func isDigit(c byte) bool {
	return c >= '0' && c <= '9'
}
