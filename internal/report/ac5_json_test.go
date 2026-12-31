// AC#5: --format json is one object with exactly these keys: requests,
// invalid, bytes, status, error_rate, top_paths, largest, slowest. status is
// an object with all of 1xx, 2xx, 3xx, 4xx, 5xx, each a count. error_rate is
// the percentage of 5xx requests rounded to two decimals, and 0 when there
// are no requests. An empty list is [].
package report

import (
	"bytes"
	"encoding/json"
	"sort"
	"strings"
	"testing"
)

func decodeObject(t *testing.T, out []byte) map[string]json.RawMessage {
	t.Helper()
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(out, &obj); err != nil {
		t.Fatalf("output is not one JSON object: %v\n%s", err, out)
	}
	return obj
}

func TestWriteJSONEmptyReportShape(t *testing.T) {
	var buf bytes.Buffer
	if err := WriteJSON(&buf, Summary{}); err != nil {
		t.Fatalf("WriteJSON returned error: %v", err)
	}
	obj := decodeObject(t, buf.Bytes())

	var keys []string
	for k := range obj {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	want := []string{"bytes", "error_rate", "invalid", "largest", "requests", "slowest", "status", "top_paths"}
	if strings.Join(keys, ",") != strings.Join(want, ",") {
		t.Errorf("keys = %v, want exactly %v", keys, want)
	}

	var status map[string]int
	if err := json.Unmarshal(obj["status"], &status); err != nil {
		t.Fatalf("status is not an object of counts: %v", err)
	}
	for _, c := range []string{"1xx", "2xx", "3xx", "4xx", "5xx"} {
		v, ok := status[c]
		if !ok {
			t.Errorf("status missing class %q", c)
		}
		if v != 0 {
			t.Errorf("status[%q] = %d, want 0", c, v)
		}
	}
	if len(status) != 5 {
		t.Errorf("status has %d keys, want 5", len(status))
	}

	if got := strings.TrimSpace(string(obj["error_rate"])); got != "0" {
		t.Errorf("error_rate = %s, want 0", got)
	}
	for _, k := range []string{"top_paths", "largest", "slowest"} {
		if got := strings.TrimSpace(string(obj[k])); got != "[]" {
			t.Errorf("%s = %s, want []", k, got)
		}
	}
}

func TestWriteJSONErrorRateRoundedToTwoDecimals(t *testing.T) {
	// 2 of 17 requests are 5xx: 11.7647...% rounds to 11.76.
	rep := Summary{
		Requests:    17,
		Status:      [5]uint64{0, 15, 0, 0, 2},
		ErrorRateBP: 1176,
	}
	var buf bytes.Buffer
	if err := WriteJSON(&buf, rep); err != nil {
		t.Fatalf("WriteJSON returned error: %v", err)
	}
	obj := decodeObject(t, buf.Bytes())
	var rate float64
	if err := json.Unmarshal(obj["error_rate"], &rate); err != nil {
		t.Fatalf("error_rate is not a number: %v", err)
	}
	if rate != 11.76 {
		t.Errorf("error_rate = %v, want 11.76", rate)
	}
}
