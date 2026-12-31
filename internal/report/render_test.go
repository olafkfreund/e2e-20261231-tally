package report

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	"tally/internal/logline"
)

func sampleSummary() Summary {
	loc := time.FixedZone("plus1", 3600)
	return Summary{
		Requests:    3,
		Invalid:     0,
		Bytes:       700,
		Status:      [5]uint64{0, 2, 0, 0, 1},
		ErrorRateBP: 3333,
		TopPaths: []PathStat{
			{Path: "/a", Requests: 2, Bytes: 600},
			{Path: "/b", Requests: 1, Bytes: 100},
		},
		Largest: []logline.Entry{{
			Time: time.Date(2027, 3, 1, 10, 0, 0, 0, loc), Method: "GET", Path: "/a", HasPath: true,
			Status: 200, Size: 500,
		}},
		Slowest: []logline.Entry{{
			Time: time.Date(2027, 3, 1, 9, 0, 2, 0, time.UTC), Method: "POST", Path: "/b", HasPath: true,
			Status: 500, Size: 100, Seconds: 1.5, HasSeconds: true,
		}},
	}
}

func emptySummary() Summary {
	return New(10).Result()
}

func TestWriteTextGolden(t *testing.T) {
	var buf bytes.Buffer
	if err := WriteText(&buf, sampleSummary()); err != nil {
		t.Fatal(err)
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
	if got := buf.String(); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestWriteTextEmpty(t *testing.T) {
	var buf bytes.Buffer
	if err := WriteText(&buf, emptySummary()); err != nil {
		t.Fatal(err)
	}
	want := "requests: 0\n" +
		"invalid: 0\n" +
		"bytes: 0\n" +
		"status: 1xx=0 2xx=0 3xx=0 4xx=0 5xx=0\n" +
		"error_rate: 0.00%\n" +
		"top paths:\n" +
		"largest:\n" +
		"slowest:\n"
	if got := buf.String(); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestWriteTextErrorRateDecimals(t *testing.T) {
	for bp, want := range map[uint64]string{
		10000: "error_rate: 100.00%\n",
		5:     "error_rate: 0.05%\n",
		550:   "error_rate: 5.50%\n",
	} {
		s := emptySummary()
		s.ErrorRateBP = bp
		var buf bytes.Buffer
		if err := WriteText(&buf, s); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(buf.String(), want) {
			t.Errorf("bp %d: output lacks %q:\n%s", bp, want, buf.String())
		}
	}
}

func TestWriteTextEscaping(t *testing.T) {
	s := emptySummary()
	bad := "/x\x1by\x7fz\tw é"
	s.TopPaths = []PathStat{{Path: bad, Requests: 1, Bytes: 2}}
	e := logline.Entry{
		Time: time.Date(2027, 3, 1, 9, 0, 0, 0, time.UTC), Method: "G\x00T", Path: bad, HasPath: true,
		Status: 200, Size: 2, Seconds: 0.25, HasSeconds: true,
	}
	s.Largest = []logline.Entry{e}
	s.Slowest = []logline.Entry{e}

	var buf bytes.Buffer
	if err := WriteText(&buf, s); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	esc := `/x\x1by\x7fz\x09w é`
	for _, want := range []string{
		"  1 2 " + esc + "\n",
		"  2 200 G\\x00T " + esc + " 2027-03-01T09:00:00Z\n",
		"  0.250 200 G\\x00T " + esc + " 2027-03-01T09:00:00Z\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
	if strings.ContainsAny(out, "\x1b\x7f\t\x00") {
		t.Errorf("raw control bytes in output: %q", out)
	}
}

// jsonKeys walks an object with a json.Decoder that is positioned before its
// opening brace and returns its keys in order, skipping the values.
func jsonKeys(t *testing.T, dec *json.Decoder) []string {
	t.Helper()
	if tok, err := dec.Token(); err != nil || tok != json.Delim('{') {
		t.Fatalf("want '{', got %v, %v", tok, err)
	}
	var keys []string
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			t.Fatal(err)
		}
		keys = append(keys, tok.(string))
		var skip json.RawMessage
		if err := dec.Decode(&skip); err != nil {
			t.Fatal(err)
		}
	}
	if tok, err := dec.Token(); err != nil || tok != json.Delim('}') {
		t.Fatalf("want '}', got %v, %v", tok, err)
	}
	return keys
}

func TestWriteJSONKeys(t *testing.T) {
	var buf bytes.Buffer
	if err := WriteJSON(&buf, sampleSummary()); err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(buf.String(), "}\n") || strings.Count(buf.String(), "\n") != 1 {
		t.Errorf("want one line ending in a newline, got %q", buf.String())
	}

	dec := json.NewDecoder(bytes.NewReader(buf.Bytes()))
	got := jsonKeys(t, dec)
	want := []string{"requests", "invalid", "bytes", "status", "error_rate", "top_paths", "largest", "slowest"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("keys = %v, want %v", got, want)
	}
	if _, err := dec.Token(); err == nil {
		t.Error("data after the object")
	}

	var raw map[string]json.RawMessage
	if err := json.Unmarshal(buf.Bytes(), &raw); err != nil {
		t.Fatal(err)
	}
	statusKeys := jsonKeys(t, json.NewDecoder(bytes.NewReader(raw["status"])))
	if want := []string{"1xx", "2xx", "3xx", "4xx", "5xx"}; !reflect.DeepEqual(statusKeys, want) {
		t.Errorf("status keys = %v, want %v", statusKeys, want)
	}

	var list []json.RawMessage
	if err := json.Unmarshal(raw["top_paths"], &list); err != nil || len(list) != 2 {
		t.Fatalf("top_paths = %s, %v", raw["top_paths"], err)
	}
	if k := jsonKeys(t, json.NewDecoder(bytes.NewReader(list[0]))); !reflect.DeepEqual(k, []string{"path", "requests", "bytes"}) {
		t.Errorf("top_paths keys = %v", k)
	}
	for _, name := range []string{"largest", "slowest"} {
		if err := json.Unmarshal(raw[name], &list); err != nil || len(list) != 1 {
			t.Fatalf("%s = %s, %v", name, raw[name], err)
		}
		k := jsonKeys(t, json.NewDecoder(bytes.NewReader(list[0])))
		if want := []string{"time", "method", "path", "status", "bytes", "seconds"}; !reflect.DeepEqual(k, want) {
			t.Errorf("%s keys = %v, want %v", name, k, want)
		}
	}
}

func TestWriteJSONValues(t *testing.T) {
	s := sampleSummary()
	noSec := s.Largest[0]
	s.Largest = []logline.Entry{noSec}
	var buf bytes.Buffer
	if err := WriteJSON(&buf, s); err != nil {
		t.Fatal(err)
	}
	want := `{"requests":3,"invalid":0,"bytes":700,` +
		`"status":{"1xx":0,"2xx":2,"3xx":0,"4xx":0,"5xx":1},"error_rate":33.33,` +
		`"top_paths":[{"path":"/a","requests":2,"bytes":600},{"path":"/b","requests":1,"bytes":100}],` +
		`"largest":[{"time":"2027-03-01T09:00:00Z","method":"GET","path":"/a","status":200,"bytes":500,"seconds":null}],` +
		`"slowest":[{"time":"2027-03-01T09:00:02Z","method":"POST","path":"/b","status":500,"bytes":100,"seconds":1.5}]}` + "\n"
	if got := buf.String(); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestWriteJSONEmpty(t *testing.T) {
	var buf bytes.Buffer
	if err := WriteJSON(&buf, emptySummary()); err != nil {
		t.Fatal(err)
	}
	want := `{"requests":0,"invalid":0,"bytes":0,` +
		`"status":{"1xx":0,"2xx":0,"3xx":0,"4xx":0,"5xx":0},"error_rate":0,` +
		`"top_paths":[],"largest":[],"slowest":[]}` + "\n"
	if got := buf.String(); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}

	// A zero Summary with nil lists must still give [].
	buf.Reset()
	if err := WriteJSON(&buf, Summary{}); err != nil {
		t.Fatal(err)
	}
	if got := buf.String(); got != want {
		t.Errorf("nil lists: got:\n%s\nwant:\n%s", got, want)
	}
}

func TestErrorRateNumber(t *testing.T) {
	for bp, want := range map[uint64]string{
		0: "0", 3333: "33.33", 6667: "66.67", 10000: "100", 550: "5.5", 5: "0.05", 100: "1",
	} {
		if got := errorRateNumber(bp); string(got) != want {
			t.Errorf("errorRateNumber(%d) = %s, want %s", bp, got, want)
		}
	}
}

func TestWriteJSONEscaping(t *testing.T) {
	s := emptySummary()
	path := "/a<b>&\x1b\x7f\t\"\\"
	s.TopPaths = []PathStat{{Path: path, Requests: 1, Bytes: 1}}
	s.Largest = []logline.Entry{{Method: "G\x1bT", Path: path, HasPath: true, Status: 200, Size: 1}}
	var buf bytes.Buffer
	if err := WriteJSON(&buf, s); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	if !strings.Contains(out, `"path":"/a<b>&\u001b`+"\x7f"+`\t\"\\"`) {
		t.Errorf("unexpected path encoding: %s", out)
	}
	var back struct {
		TopPaths []struct{ Path string } `json:"top_paths"`
		Largest  []struct{ Method string }
	}
	if err := json.Unmarshal(buf.Bytes(), &back); err != nil {
		t.Fatal(err)
	}
	if back.TopPaths[0].Path != path || back.Largest[0].Method != "G\x1bT" {
		t.Errorf("round trip lost data: %+v", back)
	}
}
