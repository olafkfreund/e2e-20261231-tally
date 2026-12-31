// AC#7: `largest` and `slowest` are lists of single requests as
// {"time","method","path","status","bytes","seconds"}. `time` is in UTC in the
// form 2027-03-01T09:00:00Z. `seconds` is the request time as a number, or null
// when the line has none. `largest` is ordered by size, largest first; `slowest`
// by request time, longest first, and holds only requests that have one.
// Requests without a path are in neither. Equal values keep the order of the input.
package report

import (
	"bytes"
	"encoding/json"
	"testing"
	"time"

	"tally/internal/logline"
)

func fptr(f float64) *float64 { return &f }

func ac7Req(loc *time.Location, sec int, method, path string, hasPath bool, size uint64, status int, seconds *float64) logline.Entry {
	e := logline.Entry{
		Time:    time.Date(2027, 3, 1, 10, 0, sec, 0, loc),
		Method:  method,
		Path:    path,
		HasPath: hasPath,
		Status:  status,
		Size:    size,
	}
	if seconds != nil {
		e.Seconds, e.HasSeconds = *seconds, true
	}
	return e
}

func ac7Build(t *testing.T) map[string]any {
	t.Helper()
	// +01:00 offset: 10:00:00+01:00 == 09:00:00Z
	loc := time.FixedZone("", 3600)
	agg := New(10)
	agg.Add(ac7Req(loc, 0, "GET", "/first", true, 500, 200, nil))
	agg.Add(ac7Req(loc, 1, "GET", "/small", true, 100, 200, fptr(1.5)))
	agg.Add(ac7Req(loc, 2, "POST", "/second", true, 500, 500, fptr(1.5)))
	agg.Add(ac7Req(loc, 3, "GET", "/big", true, 900, 200, fptr(0.25)))
	agg.Add(ac7Req(loc, 4, "GET", "/slow", true, 10, 200, fptr(9.0)))
	// no path: in neither list despite being biggest and slowest
	agg.Add(ac7Req(loc, 5, "", "", false, 5000, 200, fptr(99.0)))

	var buf bytes.Buffer
	if err := WriteJSON(&buf, agg.Result()); err != nil {
		t.Fatalf("WriteJSON: %v", err)
	}
	var out map[string]any
	if err := json.Unmarshal(buf.Bytes(), &out); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	return out
}

func ac7Paths(t *testing.T, out map[string]any, key string) []string {
	t.Helper()
	list, ok := out[key].([]any)
	if !ok {
		t.Fatalf("%s is not a list: %v", key, out[key])
	}
	var paths []string
	for _, e := range list {
		paths = append(paths, e.(map[string]any)["path"].(string))
	}
	return paths
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestLargestOrderedBySizeStableTies(t *testing.T) {
	out := ac7Build(t)
	got := ac7Paths(t, out, "largest")
	want := []string{"/big", "/first", "/second", "/small", "/slow"}
	if !equalStrings(got, want) {
		t.Errorf("largest paths = %v, want %v", got, want)
	}
}

func TestSlowestOnlyWithTimeStableTies(t *testing.T) {
	out := ac7Build(t)
	got := ac7Paths(t, out, "slowest")
	want := []string{"/slow", "/small", "/second", "/big"}
	if !equalStrings(got, want) {
		t.Errorf("slowest paths = %v, want %v", got, want)
	}
}

func TestListEntryFieldsAndUTCTime(t *testing.T) {
	out := ac7Build(t)
	largest := out["largest"].([]any)
	first := largest[0].(map[string]any)
	if len(first) != 6 {
		t.Errorf("entry has %d keys, want 6: %v", len(first), first)
	}
	if first["time"] != "2027-03-01T09:00:03Z" {
		t.Errorf("time = %v, want 2027-03-01T09:00:03Z", first["time"])
	}
	if first["method"] != "GET" || first["path"] != "/big" {
		t.Errorf("method/path = %v %v, want GET /big", first["method"], first["path"])
	}
	if first["status"] != float64(200) || first["bytes"] != float64(900) {
		t.Errorf("status/bytes = %v %v, want 200 900", first["status"], first["bytes"])
	}
	if first["seconds"] != 0.25 {
		t.Errorf("seconds = %v, want 0.25", first["seconds"])
	}
}

func TestLargestNullSeconds(t *testing.T) {
	out := ac7Build(t)
	largest := out["largest"].([]any)
	entry := largest[1].(map[string]any) // /first has no request time
	if entry["path"] != "/first" {
		t.Fatalf("second largest = %v, want /first", entry["path"])
	}
	v, present := entry["seconds"]
	if !present {
		t.Fatalf("seconds key missing, want present and null")
	}
	if v != nil {
		t.Errorf("seconds = %v, want null", v)
	}
}

func TestPathlessExcludedFromBothLists(t *testing.T) {
	out := ac7Build(t)
	for _, key := range []string{"largest", "slowest"} {
		for _, p := range ac7Paths(t, out, key) {
			if p == "" {
				t.Errorf("%s contains a request without a path", key)
			}
		}
	}
	if n := len(out["largest"].([]any)); n != 5 {
		t.Errorf("largest has %d entries, want 5", n)
	}
	if n := len(out["slowest"].([]any)); n != 4 {
		t.Errorf("slowest has %d entries, want 4", n)
	}
}
