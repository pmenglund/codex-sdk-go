package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestInventory(t *testing.T) {
	dir := t.TempDir()
	src := `package sample
// Deprecated: use New.
type Old = New
type New struct {
	// Deprecated: unused.
	Field int
}
type API interface {
	// Deprecated: unused.
	Call()
}
// Deprecated: use New.
var Value int
const (
	// Deprecated: use Active.
	Legacy = Active
	Active = 1
)
type Box[T any] struct{}
// Deprecated: use New.
//
//go:fix inline
func (*Box[T]) Method() {}
`
	if err := os.WriteFile(filepath.Join(dir, "sample.go"), []byte(src), 0600); err != nil {
		t.Fatal(err)
	}
	all := inventory{}
	if err := all.scan(dir); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"Old", "New.Field", "API.Call", "Value", "Legacy", "Box.Method"} {
		if !all["sample."+name].deprecated {
			t.Errorf("missing %s", name)
		}
	}
	if !all["sample.Box.Method"].inline || all["sample.Active"].deprecated {
		t.Fatal(all)
	}
}

func TestWindows(t *testing.T) {
	start := "v0.167.2"
	for _, tc := range []struct {
		tags string
		want bool
	}{
		{"", false},
		{"v0.167.1 v0.174.0 v0.175.0 v0.176.0", false},
		{"v0.167.2 v0.167.3 v0.174.0 v0.175.0-rc1 rust-v0.175.0", false},
		{"v0.175.0 v0.167.2 v0.174.0", true},
		{"v0.167.2 v0.174.0 v0.174.1", false},
	} {
		if got := published(strings.Fields(tc.tags)).due(start); got != tc.want {
			t.Errorf("%s: got %v", tc.tags, got)
		}
	}
}

func TestRegistryValidation(t *testing.T) {
	api := inventory{"p.Old": {deprecated: true, inline: true}, "p.New": {}}
	valid := group{Title: "Rename", Method: "go_fix", Since: "unreleased", Guidance: "Rename it.", Symbols: []mapping{{From: "p.Old", To: "p.New"}}}
	for _, tc := range []struct {
		name   string
		change func(*group)
		want   string
	}{
		{"ok", func(*group) {}, ""},
		{"bad date", func(g *group) { g.Since = "v01.3.2" }, "v01.3.2"},
		{"missing replacement", func(g *group) { g.Symbols[0].To = "p.Missing" }, "p.Missing"},
		{"duplicate", func(g *group) { g.Symbols = append(g.Symbols, g.Symbols[0]) }, "duplicate"},
		{"directive mismatch", func(g *group) { g.Method = "manual" }, "directive"},
		{"stale", func(g *group) { g.Symbols[0].From = "p.Unknown" }, "p.Unknown"},
		{"live removal", func(g *group) { g.Removed = "v1.0.0" }, "p.Old"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := valid
			g.Symbols = append([]mapping(nil), valid.Symbols...)
			tc.change(&g)
			err := validate([]group{g}, api)
			if (err == nil) != (tc.want == "") || err != nil && !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got %v, want %q", err, tc.want)
			}
		})
	}
	if err := validate(nil, api); err == nil || !strings.Contains(err.Error(), "p.Old") {
		t.Fatalf("missing coverage: %v", err)
	}
}

func TestGuide(t *testing.T) {
	path := filepath.Join(t.TempDir(), "guide.md")
	guide := render([]group{{Title: "Names", Since: "unreleased", Method: "manual", Guidance: "Keep aliases.", Symbols: []mapping{{From: "p.A", To: "p.B"}}}})
	if !bytes.Contains(guide, []byte("p.A")) || !bytes.Contains(guide, []byte("p.B")) {
		t.Fatal(string(guide))
	}
	if err := checkGuide(path, guide, true); err != nil {
		t.Fatal(err)
	}
	if err := checkGuide(path, guide, false); err != nil {
		t.Fatal(err)
	}
	if err := checkGuide(path, []byte("stale"), false); err == nil {
		t.Fatal("accepted stale guide")
	}
}

func TestReleaseHistory(t *testing.T) {
	record := func(since, removed string) []group {
		return []group{{Title: "Rename", Since: since, Removed: removed, Symbols: []mapping{{From: "p.Old"}}}}
	}
	const first = "v0.167.2"
	const candidate = "v0.176.0"
	old, next, draft := record(first, ""), record(candidate, ""), record(pending, "")
	removed := record(first, candidate)
	tags := published([]string{first, "v0.174.0", "v0.175.0"})
	for _, tc := range []struct {
		name       string
		base, head []group
		release    bool
		want       string
	}{
		{"backfill", []group{}, draft, false, ""},
		{"new record with old date", []group{}, old, false, "new migrations"},
		{"pending release", draft, draft, true, "pending"},
		{"assign", draft, next, true, ""},
		{"unpublished", nil, next, false, "unknown first release"},
		{"retry", next, next, true, ""},
		{"backdate", draft, old, true, "backdate"},
		{"change start", old, next, true, "cannot change"},
		{"dropped", old, nil, true, "keep migration history"},
		{"approved", old, removed, true, ""},
		{"too early", record("v0.174.0", ""), record("v0.174.0", candidate), true, "invalid removal"},
		{"undo removal", removed, old, true, "invalid removal"},
		{"unknown removal", old, record(first, "v0.200.0"), true, "unknown removal"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := checkHistory(tc.head, tc.base, tags, candidate, tc.release)
			if (err == nil) != (tc.want == "") || err != nil && !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got %v, want %q", err, tc.want)
			}
		})
	}
}

func TestCheckReleaseAndReview(t *testing.T) {
	t.Chdir(t.TempDir())
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1", "GIT_AUTHOR_NAME=Test", "GIT_AUTHOR_EMAIL=test@example.org", "GIT_COMMITTER_NAME=Test", "GIT_COMMITTER_EMAIL=test@example.org")
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, output)
		}
	}
	write := func(path, data string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, dir := range []string{".github", filepath.Dir(registryPath), "rpc", "protocol"} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	git("init", "-q")
	write("api.go", "package codex\n// Old was retired.\n// Deprecated: drop it.\ntype Old int\n")
	write(".github/sdk-version", "0.9.1\n")
	git("add", ".")
	git("commit", "-qm", "initial")
	git("tag", "-a", "v0.9.1", "-m", "initial")
	write(registryPath, `[{"title":"Old","method":"manual","available_since":"unreleased","guidance":"Drop it.","symbols":[{"from":"codex.Old"}]}]`)
	var out bytes.Buffer
	if err := run(true, "HEAD", false, &out); err != nil {
		t.Fatal(err)
	}
	git("add", ".")
	git("commit", "-qm", "backfill")
	write(".github/sdk-version", "0.10.0\n")
	if err := run(false, "HEAD", false, &out); err == nil || !strings.Contains(err.Error(), "pending") {
		t.Fatalf("release with pending entries: %v", err)
	}
	write(registryPath, `[{"title":"Old","method":"manual","available_since":"v0.10.0","guidance":"Drop it.","symbols":[{"from":"codex.Old"}]}]`)
	if err := run(true, "HEAD", true, &out); err != nil {
		t.Fatal(err)
	}
	git("add", ".")
	git("commit", "-qm", "first release")
	for _, tag := range []string{"v0.10.0", "v0.10.1", "v0.16.0"} {
		git("tag", "-a", tag, "-m", tag)
	}
	git("tag", "v0.17.0")
	if err := run(false, "HEAD", false, &out); err != nil || out.Len() != 0 {
		t.Fatalf("premature review: %v %s", err, &out)
	}
	git("tag", "-a", "v0.18.0", "-m", "third minor")
	if err := run(false, "HEAD", false, &out); err != nil || !strings.Contains(out.String(), "codex.Old") {
		t.Fatalf("review notice: %v %s", err, &out)
	}
	write("api.go", "package codex\n")
	write(registryPath, "[]")
	if err := run(true, "HEAD", false, &out); err == nil || !strings.Contains(err.Error(), "keep migration history") {
		t.Fatalf("unapproved deletion: %v", err)
	}
}

func TestParseRegistry(t *testing.T) {
	for _, s := range []string{`[{"typo": "unknown"}]`, `[] []`, `[bad`} {
		if _, err := parseRegistry([]byte(s)); err == nil {
			t.Fatalf("accepted %s", s)
		}
	}
}
