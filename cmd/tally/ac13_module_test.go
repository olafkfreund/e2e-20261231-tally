// AC#13: go build, go vet and go test succeed; repo has Go tests.
// go.mod declares module tally with go >= 1.23, and cmd/tally builds
// with test files present.
package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

func readGoMod(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "go.mod"))
	if err != nil {
		t.Fatalf("cannot read go.mod: %v", err)
	}
	return string(b)
}

func TestGoModDeclaresModuleTally(t *testing.T) {
	re := regexp.MustCompile(`(?m)^module\s+(\S+)\s*$`)
	m := re.FindStringSubmatch(readGoMod(t))
	if m == nil {
		t.Fatalf("go.mod has no module directive")
	}
	if m[1] != "tally" {
		t.Errorf("module = %q, want %q", m[1], "tally")
	}
}

func TestGoModGoVersionAtLeast123(t *testing.T) {
	re := regexp.MustCompile(`(?m)^go\s+(\d+)\.(\d+)(?:\.\d+)?\s*$`)
	m := re.FindStringSubmatch(readGoMod(t))
	if m == nil {
		t.Fatalf("go.mod has no go directive")
	}
	major, _ := strconv.Atoi(m[1])
	minor, _ := strconv.Atoi(m[2])
	if major < 1 || (major == 1 && minor < 23) {
		t.Errorf("go directive = %s.%s, want >= 1.23", m[1], m[2])
	}
}

func TestRepoHasGoTestFiles(t *testing.T) {
	var found int
	err := filepath.WalkDir(filepath.Join("..", ".."), func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && strings.HasSuffix(d.Name(), "_test.go") {
			found++
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk failed: %v", err)
	}
	if found == 0 {
		t.Errorf("repo contains no _test.go files")
	}
}

func TestCmdTallyBuilds(t *testing.T) {
	goBin, err := exec.LookPath("go")
	if err != nil {
		t.Skip("go toolchain not on PATH")
	}
	out := filepath.Join(t.TempDir(), "tally-bin")
	cmd := exec.Command(goBin, "build", "-o", out, "./cmd/tally")
	cmd.Dir = filepath.Join("..", "..")
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build ./cmd/tally failed: %v\n%s", err, b)
	}
	if _, err := os.Stat(out); err != nil {
		t.Errorf("built binary missing: %v", err)
	}
}
