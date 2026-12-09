package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestConsumer(t *testing.T) {
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	mod := fmt.Sprintf("module example.org/consumer\n\ngo 1.26.11\n\nrequire github.com/pmenglund/codex-sdk-go v0.0.0\nreplace github.com/pmenglund/codex-sdk-go => %q\n", filepath.ToSlash(root))
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte(mod), 0600); err != nil {
		t.Fatal(err)
	}
	src, err := os.ReadFile("testdata/consumer.go")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "consumer_test.go")
	if err := os.WriteFile(path, src, 0600); err != nil {
		t.Fatal(err)
	}

	// Use the same toolchain that built this test even if PATH points to a
	// different Go version. The temporary module must never fetch a toolchain.
	goRoot, err := exec.Command("go", "env", "GOROOT").Output()
	if err != nil {
		t.Fatal(err)
	}
	goBin := filepath.Join(strings.TrimSpace(string(goRoot)), "bin", "go")
	run := func(preview bool, args ...string) []byte {
		t.Helper()
		cmd := exec.Command(goBin, args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GOWORK=off", "GOTOOLCHAIN=local", "GOPROXY=off", "GOSUMDB=off", "GOFLAGS=")
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		out, err := cmd.Output()
		if preview {
			var exit *exec.ExitError
			if !errors.As(err, &exit) || exit.ExitCode() != 1 || !bytes.Contains(out, []byte("@@")) || stderr.Len() != 0 {
				t.Fatalf("expected migration diff, got %v\n%s%s", err, out, &stderr)
			}
		} else if err != nil {
			t.Fatalf("go %v: %v\n%s%s", args, err, out, &stderr)
		}
		return out
	}
	if version := run(false, "env", "GOVERSION"); strings.TrimSpace(string(version)) != runtime.Version() {
		t.Fatalf("consumer Go version %s, want %s", version, runtime.Version())
	}
	run(false, "test", "./...")
	preview := run(true, "fix", "-diff", "-inline", "./...")
	if unchanged, err := os.ReadFile(path); err != nil || !bytes.Equal(src, unchanged) {
		t.Fatalf("preview modified source: %v", err)
	}
	run(false, "fix", "-inline", "./...")
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	want := expectedConsumer(t, src)
	if !bytes.Equal(got, want) {
		t.Fatalf("unexpected migration:\n%s\nwant:\n%s", preview, want)
	}
	run(false, "test", "./...")
	if out := run(false, "fix", "-diff", "-inline", "./..."); len(out) != 0 {
		t.Fatalf("second pass changed source:\n%s", out)
	}
}

// Each marked line must change exactly as advertised in the guide. Everything
// else, including a method value and an embedded alias, must stay untouched.
func expectedConsumer(t *testing.T, src []byte) []byte {
	t.Helper()
	data, err := os.ReadFile("registry.json")
	if err != nil {
		t.Fatal(err)
	}
	groups, err := parseRegistry(data)
	if err != nil {
		t.Fatal(err)
	}
	fixes := map[string]string{}
	for _, g := range groups {
		if g.Method == "go_fix" && g.Removed == "" {
			for _, m := range g.Symbols {
				fixes[m.From] = m.To
			}
		}
	}
	lines := strings.Split(string(src), "\n")
	for i, line := range lines {
		from, ok := strings.CutPrefix(strings.TrimSpace(line), "// migrate ")
		if !ok {
			continue
		}
		to, ok := fixes[from]
		if !ok || i+1 == len(lines) {
			t.Fatalf("unknown or duplicate fixture %s", from)
		}
		if !strings.Contains(from, ".") || !strings.Contains(to, ".") {
			t.Fatalf("expected qualified names for %s -> %s", from, to)
		}
		old, replacement := from[strings.LastIndex(from, "."):], to[strings.LastIndex(to, "."):]
		if !strings.Contains(lines[i+1], old) {
			t.Fatalf("missing example for %s", from)
		}
		lines[i+1] = strings.Replace(lines[i+1], old, replacement, 1)
		delete(fixes, from)
	}
	if len(fixes) > 0 {
		t.Fatalf("add consumer examples for %v", fixes)
	}
	return []byte(strings.Join(lines, "\n"))
}
