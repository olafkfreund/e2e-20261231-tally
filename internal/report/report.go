// Package report aggregates access log entries into a summary: request and
// byte counts, status classes, the 5xx error rate, the most requested paths
// and the largest and slowest single requests.
package report

import (
	"math"
	"math/big"
	"sort"

	"tally/internal/logline"
)

// PathStat is the number of requests for one path and the sum of their sizes.
type PathStat struct {
	Path     string
	Requests uint64
	Bytes    uint64
}

// Summary is the result of an aggregation.
//
// Status[i] counts the requests with a status in class (i+1)xx.
// ErrorRateBP is the share of 5xx requests in basis points (hundredths of a
// percent), rounded half up; it is 0 when there are no requests.
type Summary struct {
	Requests    uint64
	Invalid     uint64
	Bytes       uint64
	Status      [5]uint64
	ErrorRateBP uint64
	TopPaths    []PathStat
	Largest     []logline.Entry
	Slowest     []logline.Entry
}

// ExceedsErrorRate reports whether the exact percentage of 5xx requests,
// before rounding, is greater than p. It is false when there are no requests.
func (s *Summary) ExceedsErrorRate(p *big.Rat) bool {
	if s.Requests == 0 {
		return false
	}
	num := new(big.Int).SetUint64(s.Status[4])
	num.Mul(num, big.NewInt(100))
	rate := new(big.Rat).SetFrac(num, new(big.Int).SetUint64(s.Requests))
	return rate.Cmp(p) > 0
}

// Aggregator collects entries. Use New to create one.
type Aggregator struct {
	top      int
	requests uint64
	invalid  uint64
	bytes    uint64
	status   [5]uint64
	paths    map[string]*PathStat
	largest  []logline.Entry
	slowest  []logline.Entry
}

// New returns an Aggregator whose lists keep at most top entries each.
// A top below 1 is treated as 1.
func New(top int) *Aggregator {
	if top < 1 {
		top = 1
	}
	return &Aggregator{
		top:   top,
		paths: make(map[string]*PathStat),
	}
}

// AddInvalid counts one line that could not be parsed.
func (a *Aggregator) AddInvalid() {
	a.invalid++
}

// Add counts one valid request that passed the filters. Requests without a
// path are counted but appear in none of the lists.
func (a *Aggregator) Add(e logline.Entry) {
	a.requests++
	a.bytes = addSat(a.bytes, e.Size)
	if class := e.Status/100 - 1; class >= 0 && class < len(a.status) {
		a.status[class]++
	}
	if !e.HasPath {
		return
	}

	ps, ok := a.paths[e.Path]
	if !ok {
		ps = &PathStat{Path: e.Path}
		a.paths[e.Path] = ps
	}
	ps.Requests++
	ps.Bytes = addSat(ps.Bytes, e.Size)

	a.largest = insertBounded(a.largest, e, a.top, func(x logline.Entry) bool {
		return x.Size >= e.Size
	})
	if e.HasSeconds {
		a.slowest = insertBounded(a.slowest, e, a.top, func(x logline.Entry) bool {
			return x.Seconds >= e.Seconds
		})
	}
}

// Result returns the summary of everything added so far. Lists are never nil.
func (a *Aggregator) Result() Summary {
	top := make([]PathStat, 0, len(a.paths))
	for _, ps := range a.paths {
		top = append(top, *ps)
	}
	sort.Slice(top, func(i, j int) bool {
		if top[i].Requests != top[j].Requests {
			return top[i].Requests > top[j].Requests
		}
		return top[i].Path < top[j].Path
	})
	if len(top) > a.top {
		top = top[:a.top]
	}

	return Summary{
		Requests:    a.requests,
		Invalid:     a.invalid,
		Bytes:       a.bytes,
		Status:      a.status,
		ErrorRateBP: errorRateBP(a.status[4], a.requests),
		TopPaths:    top,
		Largest:     append(make([]logline.Entry, 0, len(a.largest)), a.largest...),
		Slowest:     append(make([]logline.Entry, 0, len(a.slowest)), a.slowest...),
	}
}

// insertBounded inserts e into list, which is sorted best first, after every
// entry for which keepBefore is true, so equal values keep input order. The
// list is then cut to at most n entries.
func insertBounded(list []logline.Entry, e logline.Entry, n int, keepBefore func(logline.Entry) bool) []logline.Entry {
	// keepBefore is true for a prefix of the sorted list.
	i := sort.Search(len(list), func(i int) bool { return !keepBefore(list[i]) })
	if i >= n {
		return list
	}
	if len(list) < n {
		list = append(list, logline.Entry{})
	}
	copy(list[i+1:], list[i:])
	list[i] = e
	return list
}

// errorRateBP returns fivexx/requests in basis points, rounded half up,
// computed exactly: (fivexx*20000 + requests) / (2*requests).
func errorRateBP(fivexx, requests uint64) uint64 {
	if requests == 0 {
		return 0
	}
	num := new(big.Int).SetUint64(fivexx)
	num.Mul(num, big.NewInt(20000))
	den := new(big.Int).SetUint64(requests)
	num.Add(num, den)
	den.Lsh(den, 1)
	return num.Quo(num, den).Uint64()
}

// addSat adds two sizes, saturating at the largest uint64 instead of
// wrapping around.
func addSat(a, b uint64) uint64 {
	if a > math.MaxUint64-b {
		return math.MaxUint64
	}
	return a + b
}
