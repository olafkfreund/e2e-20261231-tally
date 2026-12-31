package tests

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// buildTally builds ./cmd/tally into a temporary directory and returns its path.
func buildTally(t *testing.T) string {
	t.Helper()
	goBin, err := exec.LookPath("go")
	if err != nil {
		t.Skip("go tool not found; skipping end-to-end test")
	}
	name := "tally"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	bin := filepath.Join(t.TempDir(), name)
	cmd := exec.Command(goBin, "build", "-o", bin, "./cmd/tally")
	cmd.Dir = ".."
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	return bin
}

func runBinary(t *testing.T, bin string, stdin []byte, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	var out, errb bytes.Buffer
	cmd := exec.Command(bin, args...)
	cmd.Stdin = bytes.NewReader(stdin)
	cmd.Stdout = &out
	cmd.Stderr = &errb
	err := cmd.Run()
	var exitErr *exec.ExitError
	switch {
	case err == nil:
		code = 0
	case errors.As(err, &exitErr):
		code = exitErr.ExitCode()
	default:
		t.Fatalf("run %s: %v", bin, err)
	}
	return code, out.String(), errb.String()
}

func TestAC13E2EBinary(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping end-to-end test in short mode")
	}
	bin := buildTally(t)
	in := joinLines(acLine200, acLine200b, acLine500)
	log := tempFile(t, "access.log", in)
	zipped := tempFile(t, "access.log.1", gz(t, in))

	t.Run("text from stdin", func(t *testing.T) {
		code, out, errs := runBinary(t, bin, in, "--top", "1")
		want := strings.Replace(specText, "  1 100 /b\n", "", 1)
		if code != 0 || errs != "" || out != want {
			t.Fatalf("code=%d stderr=%q out=\n%s", code, errs, out)
		}
	})
	t.Run("json from files", func(t *testing.T) {
		code, out, _ := runBinary(t, bin, nil, "--format=json", log, zipped)
		if code != 0 || !strings.HasPrefix(out, "{") || !strings.Contains(out, `"requests":6`) {
			t.Fatalf("code=%d out=%q", code, out)
		}
	})
	t.Run("max error rate", func(t *testing.T) {
		code, out, _ := runBinary(t, bin, in, "--max-error-rate", "10")
		if code != 1 || !strings.HasPrefix(out, "requests: 3\n") {
			t.Fatalf("code=%d out=%q", code, out)
		}
	})
	t.Run("usage error", func(t *testing.T) {
		code, out, errs := runBinary(t, bin, in, "--format", "xml")
		if code != 2 || out != "" || errs == "" {
			t.Fatalf("code=%d out=%q stderr=%q", code, out, errs)
		}
	})
	t.Run("input error", func(t *testing.T) {
		missing := filepath.Join(t.TempDir(), "nope.log")
		code, out, errs := runBinary(t, bin, nil, log, missing)
		if code != 3 || out != "" || errs == "" {
			t.Fatalf("code=%d out=%q stderr=%q", code, out, errs)
		}
	})
	t.Run("writes no files", func(t *testing.T) {
		dir := t.TempDir()
		cmd := exec.Command(bin, log)
		cmd.Dir = dir
		if err := cmd.Run(); err != nil {
			t.Fatal(err)
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		if len(entries) != 0 {
			t.Fatalf("tally created files: %v", entries)
		}
	})
}
