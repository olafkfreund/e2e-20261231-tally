// Criterion (AC#6): top_paths lists paths with the most requests first, ties
// broken by path byte order (ascending); each entry sums bytes for its path;
// requests without a path are excluded.
package report

import (
	"testing"

	"tally/internal/logline"
)

func pathEntry(p string, size uint64) logline.Entry {
	return logline.Entry{Path: p, HasPath: true, Status: 200, Size: size}
}

func TestTopPathsOrderSumsAndExcludesPathless(t *testing.T) {
	agg := New(10)

	// /b: 3 requests, 30 bytes total
	agg.Add(pathEntry("/b", 10))
	agg.Add(pathEntry("/b", 10))
	agg.Add(pathEntry("/b", 10))
	// /z and /a and /B: 2 requests each (tie)
	agg.Add(pathEntry("/z", 1))
	agg.Add(pathEntry("/z", 2))
	agg.Add(pathEntry("/a", 5))
	agg.Add(pathEntry("/a", 7))
	agg.Add(pathEntry("/B", 100))
	agg.Add(pathEntry("/B", 200))
	// /c: 1 request
	agg.Add(pathEntry("/c", 9))
	// pathless requests must be excluded
	for i := 0; i < 4; i++ {
		agg.Add(logline.Entry{Status: 200, Size: 999})
	}

	res := agg.Result()
	got := res.TopPaths

	want := []struct {
		path     string
		requests uint64
		bytes    uint64
	}{
		{"/b", 3, 30},
		{"/B", 2, 300}, // 'B' (0x42) sorts before 'a' (0x61) and 'z'
		{"/a", 2, 12},
		{"/z", 2, 3},
		{"/c", 1, 9},
	}

	if len(got) != len(want) {
		t.Fatalf("len(top_paths) = %d, want %d: %+v", len(got), len(want), got)
	}
	for i, w := range want {
		if got[i].Path != w.path {
			t.Errorf("top_paths[%d].Path = %q, want %q", i, got[i].Path, w.path)
		}
		if got[i].Requests != w.requests {
			t.Errorf("top_paths[%d].Requests = %d, want %d", i, got[i].Requests, w.requests)
		}
		if got[i].Bytes != w.bytes {
			t.Errorf("top_paths[%d].Bytes = %d, want %d", i, got[i].Bytes, w.bytes)
		}
	}
	for i, p := range got {
		if p.Path == "" {
			t.Errorf("top_paths[%d] has empty path; pathless requests must be excluded", i)
		}
	}
}
