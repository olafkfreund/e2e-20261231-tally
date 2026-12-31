// AC#10: text output is exactly these lines:
//
//	requests: 3
//	invalid: 0
//	bytes: 700
//	status: 1xx=0 2xx=2 3xx=0 4xx=0 5xx=1
//	error_rate: 33.33%
//	top paths:
//	  2 600 /a
//	  1 100 /b
//	largest:
//	  500 200 GET /a 2027-03-01T09:00:00Z
//	slowest:
//	  1.500 500 POST /b 2027-03-01T09:00:02Z
//
// error_rate always has two decimals; an empty list is its heading alone;
// bytes below 0x20 and 0x7f in a method or path are written as \xNN (lowercase hex).
package report

import (
	"bytes"
	"testing"
	"time"

	"tally/internal/logline"
)

func TestWriteTextExactReport(t *testing.T) {
	rep := Summary{
		Requests:    3,
		Invalid:     0,
		Bytes:       700,
		Status:      [5]uint64{0, 2, 0, 0, 1},
		ErrorRateBP: 3333,
		TopPaths: []PathStat{
			{Path: "/a", Requests: 2, Bytes: 600},
			{Path: "/b", Requests: 1, Bytes: 100},
		},
		Largest: []logline.Entry{
			{Time: time.Date(2027, 3, 1, 9, 0, 0, 0, time.UTC), Method: "GET", Path: "/a", HasPath: true, Status: 200, Size: 500},
		},
		Slowest: []logline.Entry{
			{Time: time.Date(2027, 3, 1, 9, 0, 2, 0, time.UTC), Method: "POST", Path: "/b", HasPath: true, Status: 500, Size: 100, Seconds: 1.5, HasSeconds: true},
		},
	}
	want := "requests: 3\n" +
		"invalid: 0\n" +
		"bytes: 700\n" +
		"status: 1xx=0 2xx=2 3xx=0 4xx=0 5xx=1\n" +
		"error_rate: 33.33%\n" +
		"top paths:\n" +
		"  2 600 /a\n" +
		"  1 100 /b\n" +
		"largest:\n" +
		"  500 200 GET /a 2027-03-01T09:00:00Z\n" +
		"slowest:\n" +
		"  1.500 500 POST /b 2027-03-01T09:00:02Z\n"
	var buf bytes.Buffer
	if err := WriteText(&buf, rep); err != nil {
		t.Fatalf("WriteText error: %v", err)
	}
	if got := buf.String(); got != want {
		t.Errorf("got:\n%q\nwant:\n%q", got, want)
	}
}

func TestWriteTextEmptyListsAndZeroErrorRate(t *testing.T) {
	rep := Summary{}
	want := "requests: 0\n" +
		"invalid: 0\n" +
		"bytes: 0\n" +
		"status: 1xx=0 2xx=0 3xx=0 4xx=0 5xx=0\n" +
		"error_rate: 0.00%\n" +
		"top paths:\n" +
		"largest:\n" +
		"slowest:\n"
	var buf bytes.Buffer
	if err := WriteText(&buf, rep); err != nil {
		t.Fatalf("WriteText error: %v", err)
	}
	if got := buf.String(); got != want {
		t.Errorf("got:\n%q\nwant:\n%q", got, want)
	}
}

func TestWriteTextEscapesControlBytes(t *testing.T) {
	rep := Summary{
		Requests: 1,
		Bytes:    10,
		Status:   [5]uint64{0, 1, 0, 0, 0},
		TopPaths: []PathStat{{Path: "/a\x1b[31m\x7f\x00", Requests: 1, Bytes: 10}},
		Largest: []logline.Entry{
			{Time: time.Date(2027, 3, 1, 9, 0, 0, 0, time.UTC), Method: "G\tT", Path: "/a\x1b\x7f", HasPath: true, Status: 200, Size: 10},
		},
	}
	want := "requests: 1\n" +
		"invalid: 0\n" +
		"bytes: 10\n" +
		"status: 1xx=0 2xx=1 3xx=0 4xx=0 5xx=0\n" +
		"error_rate: 0.00%\n" +
		"top paths:\n" +
		"  1 10 /a\\x1b[31m\\x7f\\x00\n" +
		"largest:\n" +
		"  10 200 G\\x09T /a\\x1b\\x7f 2027-03-01T09:00:00Z\n" +
		"slowest:\n"
	var buf bytes.Buffer
	if err := WriteText(&buf, rep); err != nil {
		t.Fatalf("WriteText error: %v", err)
	}
	if got := buf.String(); got != want {
		t.Errorf("got:\n%q\nwant:\n%q", got, want)
	}
}
