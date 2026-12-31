package report

import (
	"math"
	"math/big"
	"reflect"
	"testing"

	"tally/internal/logline"
)

func entry(path string, status int, size uint64) logline.Entry {
	return logline.Entry{Method: "GET", Path: path, HasPath: true, Status: status, Size: size}
}

func timed(path string, seconds float64) logline.Entry {
	e := entry(path, 200, 0)
	e.Seconds, e.HasSeconds = seconds, true
	return e
}

func paths(list []logline.Entry) []string {
	out := []string{}
	for _, e := range list {
		out = append(out, e.Path)
	}
	return out
}

func TestCounts(t *testing.T) {
	a := New(10)
	a.AddInvalid()
	a.AddInvalid()
	a.Add(entry("/a", 101, 1))
	a.Add(entry("/a", 204, 2))
	a.Add(entry("/b", 301, 3))
	a.Add(entry("/b", 404, 4))
	a.Add(logline.Entry{Status: 503, Size: 5}) // no path
	s := a.Result()
	if s.Requests != 5 || s.Invalid != 2 || s.Bytes != 15 {
		t.Fatalf("requests/invalid/bytes = %d/%d/%d", s.Requests, s.Invalid, s.Bytes)
	}
	if s.Status != [5]uint64{1, 1, 1, 1, 1} {
		t.Fatalf("status = %v", s.Status)
	}
	if s.ErrorRateBP != 2000 {
		t.Fatalf("error rate = %d", s.ErrorRateBP)
	}
}

func TestEmptyResult(t *testing.T) {
	s := New(10).Result()
	if s.Requests != 0 || s.ErrorRateBP != 0 {
		t.Fatalf("got %+v", s)
	}
	if s.TopPaths == nil || s.Largest == nil || s.Slowest == nil {
		t.Fatal("lists must be non-nil")
	}
	if s.ExceedsErrorRate(big.NewRat(0, 1)) {
		t.Fatal("no requests must not exceed")
	}
}

func TestTopPathsOrder(t *testing.T) {
	a := New(10)
	for _, p := range []string{"/b", "/a", "/c", "/b", "/c", "/B", "", "/é", "/a"} {
		a.Add(entry(p, 200, 10))
	}
	a.Add(logline.Entry{Path: "/z", Status: 200, Size: 1}) // HasPath false
	got := a.Result().TopPaths
	want := []PathStat{
		{"/a", 2, 20}, {"/b", 2, 20}, {"/c", 2, 20},
		{"", 1, 10}, {"/B", 1, 10}, {"/é", 1, 10},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("top paths = %v, want %v", got, want)
	}
}

func TestLargestStable(t *testing.T) {
	a := New(10)
	a.Add(entry("/1", 200, 5))
	a.Add(entry("/2", 200, 9))
	a.Add(entry("/3", 200, 5))
	a.Add(logline.Entry{Status: 200, Size: 100}) // no path
	a.Add(entry("/4", 200, 9))
	a.Add(entry("/5", 200, 0))
	got := paths(a.Result().Largest)
	want := []string{"/2", "/4", "/1", "/3", "/5"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("largest = %v, want %v", got, want)
	}
}

func TestSlowestStable(t *testing.T) {
	a := New(10)
	a.Add(timed("/1", 0.5))
	a.Add(entry("/untimed", 200, 1000))
	a.Add(timed("/2", 2))
	a.Add(timed("/3", 0.5))
	np := timed("", 99)
	np.HasPath = false
	a.Add(np)
	a.Add(timed("/4", 2))
	s := a.Result()
	got := paths(s.Slowest)
	want := []string{"/2", "/4", "/1", "/3"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("slowest = %v, want %v", got, want)
	}
	if s.Requests != 6 {
		t.Fatalf("requests = %d", s.Requests)
	}
}

func TestTopTruncation(t *testing.T) {
	a := New(2)
	for i, p := range []string{"/a", "/b", "/c", "/d", "/a", "/c"} {
		e := timed(p, float64(i))
		e.Size = uint64(i)
		a.Add(e)
	}
	// An equal value arriving later must not displace earlier ones.
	e := timed("/late", 5)
	e.Size = 5
	a.Add(e)
	s := a.Result()
	if got, want := s.TopPaths, []PathStat{{"/a", 2, 4}, {"/c", 2, 7}}; !reflect.DeepEqual(got, want) {
		t.Fatalf("top paths = %v, want %v", got, want)
	}
	if got, want := paths(s.Largest), []string{"/c", "/late"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("largest = %v, want %v", got, want)
	}
	if got, want := paths(s.Slowest), []string{"/c", "/late"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("slowest = %v, want %v", got, want)
	}

	one := New(1)
	one.Add(entry("/x", 200, 1))
	one.Add(entry("/y", 200, 1))
	if got := paths(one.Result().Largest); !reflect.DeepEqual(got, []string{"/x"}) {
		t.Fatalf("top 1 largest = %v", got)
	}
}

func TestResultIsCopy(t *testing.T) {
	a := New(3)
	a.Add(entry("/a", 200, 1))
	s := a.Result()
	a.Add(entry("/b", 200, 2))
	if got := paths(s.Largest); !reflect.DeepEqual(got, []string{"/a"}) {
		t.Fatalf("earlier result changed: %v", got)
	}
}

func TestBytesSaturate(t *testing.T) {
	a := New(10)
	a.Add(entry("/a", 200, math.MaxUint64))
	a.Add(entry("/a", 200, 1))
	s := a.Result()
	if s.Bytes != math.MaxUint64 || s.TopPaths[0].Bytes != math.MaxUint64 {
		t.Fatalf("bytes = %d / %d", s.Bytes, s.TopPaths[0].Bytes)
	}
}

func TestErrorRateBP(t *testing.T) {
	tests := []struct{ fivexx, requests, want uint64 }{
		{0, 0, 0},
		{1, 3, 3333},
		{2, 3, 6667},
		{1, 2, 5000},
		{3, 3, 10000},
		{0, 7, 0},
		{1, 20000, 1}, // 0.5 bp rounds up
		{1, 20001, 0}, // just under 0.5 bp
		{1, 8, 1250},
		{math.MaxUint64, math.MaxUint64, 10000},
	}
	for _, tt := range tests {
		if got := errorRateBP(tt.fivexx, tt.requests); got != tt.want {
			t.Errorf("errorRateBP(%d, %d) = %d, want %d", tt.fivexx, tt.requests, got, tt.want)
		}
	}
}

func rat(t *testing.T, s string) *big.Rat {
	t.Helper()
	r, ok := new(big.Rat).SetString(s)
	if !ok {
		t.Fatalf("bad rat %q", s)
	}
	return r
}

func TestExceedsErrorRate(t *testing.T) {
	summary := func(fivexx, requests uint64) *Summary {
		return &Summary{Requests: requests, Status: [5]uint64{0, requests - fivexx, 0, 0, fivexx}}
	}
	tests := []struct {
		fivexx, requests uint64
		p                string
		want             bool
	}{
		{1, 3, "33.33", true},
		{1, 3, "33.34", false},
		{1, 3, "33.333333", true},
		{1, 2, "50", false},
		{1, 2, "49.99", true},
		{0, 5, "0", false},
		{1, 5, "0", true},
		{5, 5, "100", false},
		{5, 5, "99.999", true},
	}
	for _, tt := range tests {
		if got := summary(tt.fivexx, tt.requests).ExceedsErrorRate(rat(t, tt.p)); got != tt.want {
			t.Errorf("%d/%d > %s = %v, want %v", tt.fivexx, tt.requests, tt.p, got, tt.want)
		}
	}
	if (&Summary{}).ExceedsErrorRate(rat(t, "0")) {
		t.Error("0 requests must not exceed")
	}
}
