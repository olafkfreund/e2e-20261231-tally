package report

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"

	"tally/internal/logline"
)

// timeLayout is the UTC form used for request times in both outputs.
const timeLayout = "2006-01-02T15:04:05Z"

// WriteText writes the summary in the plain text layout, one item per line.
// Methods and paths have their control bytes escaped as \xNN.
func WriteText(w io.Writer, s Summary) error {
	bw := bufio.NewWriter(w)
	fmt.Fprintf(bw, "requests: %d\n", s.Requests)
	fmt.Fprintf(bw, "invalid: %d\n", s.Invalid)
	fmt.Fprintf(bw, "bytes: %d\n", s.Bytes)
	fmt.Fprintf(bw, "status: 1xx=%d 2xx=%d 3xx=%d 4xx=%d 5xx=%d\n",
		s.Status[0], s.Status[1], s.Status[2], s.Status[3], s.Status[4])
	fmt.Fprintf(bw, "error_rate: %d.%02d%%\n", s.ErrorRateBP/100, s.ErrorRateBP%100)

	fmt.Fprintln(bw, "top paths:")
	for _, p := range s.TopPaths {
		fmt.Fprintf(bw, "  %d %d %s\n", p.Requests, p.Bytes, escapeControl(p.Path))
	}
	fmt.Fprintln(bw, "largest:")
	for _, e := range s.Largest {
		fmt.Fprintf(bw, "  %d %d %s %s %s\n", e.Size, e.Status,
			escapeControl(e.Method), escapeControl(e.Path), formatTime(e.Time))
	}
	fmt.Fprintln(bw, "slowest:")
	for _, e := range s.Slowest {
		fmt.Fprintf(bw, "  %.3f %d %s %s %s\n", e.Seconds, e.Status,
			escapeControl(e.Method), escapeControl(e.Path), formatTime(e.Time))
	}
	return bw.Flush()
}

type jsonStatus struct {
	C1xx uint64 `json:"1xx"`
	C2xx uint64 `json:"2xx"`
	C3xx uint64 `json:"3xx"`
	C4xx uint64 `json:"4xx"`
	C5xx uint64 `json:"5xx"`
}

type jsonPath struct {
	Path     string `json:"path"`
	Requests uint64 `json:"requests"`
	Bytes    uint64 `json:"bytes"`
}

type jsonEntry struct {
	Time    string   `json:"time"`
	Method  string   `json:"method"`
	Path    string   `json:"path"`
	Status  int      `json:"status"`
	Bytes   uint64   `json:"bytes"`
	Seconds *float64 `json:"seconds"`
}

type jsonSummary struct {
	Requests  uint64      `json:"requests"`
	Invalid   uint64      `json:"invalid"`
	Bytes     uint64      `json:"bytes"`
	Status    jsonStatus  `json:"status"`
	ErrorRate json.Number `json:"error_rate"`
	TopPaths  []jsonPath  `json:"top_paths"`
	Largest   []jsonEntry `json:"largest"`
	Slowest   []jsonEntry `json:"slowest"`
}

// WriteJSON writes the summary as one JSON object followed by a newline.
// Empty lists are written as [] and a missing request time as null.
func WriteJSON(w io.Writer, s Summary) error {
	out := jsonSummary{
		Requests: s.Requests,
		Invalid:  s.Invalid,
		Bytes:    s.Bytes,
		Status: jsonStatus{
			C1xx: s.Status[0],
			C2xx: s.Status[1],
			C3xx: s.Status[2],
			C4xx: s.Status[3],
			C5xx: s.Status[4],
		},
		ErrorRate: errorRateNumber(s.ErrorRateBP),
		TopPaths:  make([]jsonPath, 0, len(s.TopPaths)),
		Largest:   jsonEntries(s.Largest),
		Slowest:   jsonEntries(s.Slowest),
	}
	for _, p := range s.TopPaths {
		out.TopPaths = append(out.TopPaths, jsonPath{Path: p.Path, Requests: p.Requests, Bytes: p.Bytes})
	}

	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	return enc.Encode(out)
}

func jsonEntries(list []logline.Entry) []jsonEntry {
	out := make([]jsonEntry, 0, len(list))
	for _, e := range list {
		je := jsonEntry{
			Time:   formatTime(e.Time),
			Method: e.Method,
			Path:   e.Path,
			Status: e.Status,
			Bytes:  e.Size,
		}
		if e.HasSeconds {
			sec := e.Seconds
			je.Seconds = &sec
		}
		out = append(out, je)
	}
	return out
}

// errorRateNumber writes basis points as a percentage with at most two
// decimals and no trailing zeros, e.g. 3333 -> 33.33, 550 -> 5.5, 0 -> 0.
func errorRateNumber(bp uint64) json.Number {
	whole, frac := bp/100, bp%100
	if frac == 0 {
		return json.Number(fmt.Sprintf("%d", whole))
	}
	return json.Number(strings.TrimSuffix(fmt.Sprintf("%d.%02d", whole, frac), "0"))
}

func formatTime(t time.Time) string {
	return t.UTC().Format(timeLayout)
}

// escapeControl writes every byte below 0x20 and the byte 0x7f as \xNN with
// lowercase hex digits and leaves all other bytes unchanged.
func escapeControl(s string) string {
	i := strings.IndexFunc(s, func(r rune) bool { return r < 0x20 || r == 0x7f })
	if i < 0 {
		return s
	}
	var b strings.Builder
	b.WriteString(s[:i])
	for j := i; j < len(s); j++ {
		c := s[j]
		if c < 0x20 || c == 0x7f {
			fmt.Fprintf(&b, `\x%02x`, c)
		} else {
			b.WriteByte(c)
		}
	}
	return b.String()
}
