package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pmenglund/codex-sdk-go/protocol"
)

func TestStableSchemaTree(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "codex-rs", "app-server-protocol", "schema", "json")
	if _, err := schemaDigest(dir); err == nil {
		t.Fatal("accepted missing tree")
	}
	if err := os.MkdirAll(filepath.Join(dir, "v2"), 0755); err != nil {
		t.Fatal(err)
	}
	if _, err := schemaDigest(dir); err == nil {
		t.Fatal("accepted empty tree")
	}
	name := filepath.Join(dir, "v2", "Example.json")
	writeJSON(t, name, map[string]any{"x": true})
	hash, err := schemaDigest(dir)
	if err != nil || len(hash) != 64 {
		t.Fatalf("hash %s: %v", hash, err)
	}
	var out bytes.Buffer
	if err := runGenerator([]string{"-schema-digest", dir}, &out); err != nil || out.String() != hash+"\n" {
		t.Fatalf("digest %s: %v", out.String(), err)
	}
	for _, args := range [][]string{{"unexpected"}, {"-schema-digest", dir, "-review", root}, {"-schema-digest", filepath.Join(dir, "missing")}, {"-review"}} {
		if err := runGenerator(args, &out); err == nil {
			t.Fatalf("accepted %v", args)
		}
	}
	writeJSON(t, name, map[string]any{"x": false})
	if next, err := schemaDigest(dir); err != nil || next == hash {
		t.Fatalf("bytes: %s %v", next, err)
	}
	writeJSON(t, name, map[string]any{"x": true})
	if err := os.Rename(name, filepath.Join(dir, "Example.json")); err != nil {
		t.Fatal(err)
	}
	if next, err := schemaDigest(dir); err != nil || next == hash {
		t.Fatalf("paths: %s %v", next, err)
	}
	if err := os.Symlink(filepath.Join(dir, "Example.json"), name); err != nil {
		t.Skip(err)
	}
	if _, err := schemaDigest(dir); err == nil {
		t.Fatal("accepted symlink")
	}
}

func TestReleaseAPIDiff(t *testing.T) {
	snapshot := func(src string) []string {
		root := t.TempDir()
		for _, pkg := range []string{".", "rpc", "protocol"} {
			if err := os.MkdirAll(filepath.Join(root, pkg), 0755); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.WriteFile(filepath.Join(root, "public.go"), []byte("package codex\n"+src), 0644); err != nil {
			t.Fatal(err)
		}
		got, err := publicDeclarations(root)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	old := snapshot("type T struct{ X int }; type A = T; func (T) Read() int {return 1}; const C = 1")
	newAPI := snapshot("type T struct{ X string }; type A T; func (T) Read() bool {return true}; const C = 2; type Handler interface { Handle(T) }; func private(){}")
	var b bytes.Buffer
	reportDelta(&b, "API", old, newAPI)
	for _, want := range []string{"X int", "X string", "type A = T", "type A T", "Read() int", "Read() bool", "Handle(T)", "C = 2"} {
		if !strings.Contains(b.String(), want) {
			t.Errorf("no %q in %s", want, b.String())
		}
	}
	if strings.Contains(b.String(), "private") || strings.Contains(b.String(), "return") {
		t.Fatal(b.String())
	}
}

func TestReviewReleaseIsDiagnostic(t *testing.T) {
	base, sdk := t.TempDir(), t.TempDir()
	for _, root := range []string{base, sdk} {
		for _, dir := range []string{"schemas", "protocol", "rpc"} {
			if err := os.MkdirAll(filepath.Join(root, dir), 0755); err != nil {
				t.Fatal(err)
			}
		}
		for _, name := range []string{"ClientRequest", "ServerRequest", "ServerNotification"} {
			writeJSON(t, filepath.Join(root, "schemas", name+".json"), map[string]any{"title": name, "type": "object", "oneOf": []any{}})
		}
	}
	put := func(root, name, content string) {
		if err := os.WriteFile(filepath.Join(root, name), []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
	}
	put(base, "protocol/types_gen.go", "package protocol; type Missing interface{}")
	put(sdk, "protocol/types_gen.go", "invalid untouched generated file")
	put(sdk, "adapter.go", "package codex; type Adapter struct{}")
	writeJSON(t, filepath.Join(sdk, "schemas", "Sample.json"), map[string]any{"type": "object", "title": "Sample", "properties": map[string]any{"field": map[string]any{"type": "string"}}})
	put(sdk, "go.mod", "module test")
	if err := os.MkdirAll(filepath.Join(sdk, "internal/codegen"), 0755); err != nil {
		t.Fatal(err)
	}
	put(sdk, "internal/codegen/main.go", "package main")
	t.Chdir(sdk)
	upstream := t.TempDir()
	t.Setenv(codexRepoRootEnv, upstream)
	t.Setenv(codexRepoRefEnv, "")
	oldGit := gitCombinedOutput
	t.Cleanup(func() { gitCombinedOutput = oldGit })
	gitCombinedOutput = func(args ...string) ([]byte, error) { return []byte(testCodexCommit), nil }
	schemas := filepath.Join(upstream, "codex-rs/app-server-protocol/schema/json")
	if err := os.MkdirAll(filepath.Dir(schemas), 0755); err != nil {
		t.Fatal(err)
	}
	put(upstream, "codex-rs/Cargo.toml", "[workspace.package]\nversion = \""+testCodexVersion+"\"\n")
	var out bytes.Buffer
	if err := runGenerator(nil, &out); err == nil {
		t.Fatal("accepted missing upstream schema tree")
	}
	if err := os.Rename(filepath.Join(sdk, "schemas"), schemas); err != nil {
		t.Fatal(err)
	}
	if err := runGenerator([]string{"-review", base}, &out); err != nil {
		t.Fatal(err)
	}
	for _, expected := range []string{"- type Missing interface{}", "+ codex type Adapter", "Sample", "Union inventory sha256", "Opaque inventory sha256"} {
		if !strings.Contains(out.String(), expected) {
			t.Errorf("missing %q in %s", expected, out.String())
		}
	}
	if b, err := os.ReadFile(filepath.Join(sdk, "protocol/types_gen.go")); err != nil || string(b) != "invalid untouched generated file" {
		t.Fatal("preview overwrote SDK output")
	}
	t.Setenv("CODEX_PRINT_UNION_INVENTORY", "1")
	if err := runGenerator(nil, &out); err == nil || !strings.Contains(err.Error(), "schema union inventory changed") {
		t.Fatal("preview approved inventory")
	}

	// A partial preview is unsafe to interpret as an empty API delta.
	for _, tc := range []struct {
		name, root, file, data, want string
	}{
		{"malformed published API", base, "rpc/old.go", "bad", "old.go"},
		{"malformed local adapter", sdk, "adapter_new.go", "bad", "adapter_new.go"},
		{"changed protocol default", schemas, "ConfigRequirements.json", `{"title":"ConfigRequirements","properties":{"allowLocal":{"type":"boolean","default":false}}}`, "ConfigRequirements.allowLocal"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := os.WriteFile(filepath.Join(tc.root, tc.file), []byte(tc.data), 0600); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if err := os.Remove(filepath.Join(tc.root, tc.file)); err != nil {
					t.Fatal(err)
				}
			})
			var report bytes.Buffer
			err := runGenerator([]string{"-review", base}, &report)
			if err == nil || !strings.Contains(err.Error(), tc.want) || strings.Contains(report.String(), "Exported Go declarations") {
				t.Fatalf("invalid release preview: %v\n%s", err, report.String())
			}
		})
	}
	t.Run("unavailable preview directory", func(t *testing.T) {
		t.Setenv("TMPDIR", filepath.Join(sdk, "missing"))
		if err := reviewRelease(&out, base, sdk, schemas, testCodexCommit, testCodexVersion); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("expected a preview creation error: %v", err)
		}
	})
	t.Run("missing adapter package", func(t *testing.T) {
		if err := os.Remove(filepath.Join(sdk, "rpc")); err != nil {
			t.Fatal(err)
		}
		if err := runGenerator([]string{"-review", base}, &out); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("missing SDK package: %v", err)
		}
	})
}

// TestExternalReproductionWhenConfigured starts from an empty output directory.
// This also detects obsolete generated files and new files omitted from Git.
func TestExternalReproductionWhenConfigured(t *testing.T) {
	schema := os.Getenv("CODEX_SCHEMA_TEST_DIR")
	if schema == "" {
		t.Skip("set CODEX_SCHEMA_TEST_DIR to verify the checked-in SDK against a stable schema tree")
	}
	sdk, err := repoRoot()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := collectDiscriminatedUnions(schema, true); err != nil {
		t.Fatal(err)
	}
	temp := t.TempDir()
	if err := generateProtocolTypes(schema, temp, protocol.GeneratedCodexCommit, protocol.GeneratedCodexVersion); err != nil {
		t.Fatal(err)
	}
	if err := generateRPCStubs(schema, temp, protocol.GeneratedCodexCommit); err != nil {
		t.Fatal(err)
	}
	for _, pkg := range []string{"protocol", "rpc"} {
		files := func(root string) map[string]string {
			t.Helper()
			paths, err := filepath.Glob(filepath.Join(root, pkg, "*_gen.go"))
			if err != nil || len(paths) == 0 {
				t.Fatalf("generated files in %s: %v", pkg, err)
			}
			data := map[string]string{}
			for _, path := range paths {
				b, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				data[filepath.Base(path)] = string(b)
			}
			return data
		}
		want, got := files(temp), files(sdk)
		for file, content := range want {
			if got[file] != content {
				t.Errorf("%s/%s missing or stale, rerun prepare", pkg, file)
			}
			delete(got, file)
		}
		for file := range got {
			t.Errorf("unexpected generated file %s/%s", pkg, file)
		}
	}
}

func TestReviewRejectsIncompleteInputs(t *testing.T) {
	// Preview errors must surface instead of reporting an empty API delta.
	base, sdk := t.TempDir(), t.TempDir()
	old := filepath.Join(base, "schemas")
	next := filepath.Join(sdk, "schemas")
	report := func(want string) {
		t.Helper()
		var out bytes.Buffer
		if err := reviewRelease(&out, base, sdk, next, testCodexCommit, testCodexVersion); err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("expected %q, got %v", want, err)
		}
	}
	report(old)
	for _, dir := range []string{old, next, filepath.Join(base, "protocol")} {
		if err := os.Mkdir(dir, 0755); err != nil {
			t.Fatal(err)
		}
		if dir == old {
			report(next)
		}
	}
	writeJSON(t, filepath.Join(next, "Bad.json"), map[string]any{"type": "object", "title": "Bad"})
	report("types_gen.go")
	types := filepath.Join(base, "protocol", "types_gen.go")
	if err := os.WriteFile(types, []byte("invalid"), 0644); err != nil {
		t.Fatal(err)
	}
	report("parse generated source")
	if err := os.WriteFile(types, []byte("package protocol"), 0644); err != nil {
		t.Fatal(err)
	}
	report("ClientRequest.json")
	if err := os.WriteFile(filepath.Join(next, "Bad.json"), []byte("{"), 0644); err != nil {
		t.Fatal(err)
	}
	report("decode union inventory")
	if err := validateUnionInventory(next); err == nil || !strings.Contains(err.Error(), "decode union inventory") {
		t.Fatalf("strict generation accepted malformed inventory: %v", err)
	}
	if _, err := publicDeclarations(sdk); err == nil {
		t.Fatal("accepted missing public package")
	}
	if err := os.WriteFile(filepath.Join(sdk, "broken.go"), []byte("invalid"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := publicDeclarations(sdk); err == nil {
		t.Fatal("accepted malformed public declaration")
	}
}

func TestGenerationRejectsIncompleteSource(t *testing.T) {
	var out bytes.Buffer
	root := t.TempDir()
	t.Setenv(codexRepoRootEnv, root)
	t.Setenv(codexRepoRefEnv, "")
	check := func(want string) {
		t.Helper()
		if err := runGenerator(nil, &out); err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("wanted %q, got %v", want, err)
		}
	}
	check("does not contain codex-rs")
	if err := os.Mkdir(filepath.Join(root, "codex-rs"), 0755); err != nil {
		t.Fatal(err)
	}
	oldGit := gitCombinedOutput
	t.Cleanup(func() { gitCombinedOutput = oldGit })
	t.Run("missing pinned reference", func(t *testing.T) {
		t.Setenv(codexRepoRefEnv, "missing")
		gitCombinedOutput = func(...string) ([]byte, error) { return nil, errors.New("unknown upstream ref") }
		if err := runGenerator(nil, &out); err == nil || !strings.Contains(err.Error(), "create codex worktree") {
			t.Fatalf("fell back to the wrong checkout: %v", err)
		}
	})
	t.Run("unavailable scratch directory", func(t *testing.T) {
		t.Setenv("TMPDIR", filepath.Join(root, "missing"))
		if err := runGenerator(nil, &out); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("expected a workspace creation error: %v", err)
		}
	})
	gitCombinedOutput = func(...string) ([]byte, error) { return nil, nil }
	check("empty hash")
	gitCombinedOutput = func(...string) ([]byte, error) { return []byte(testCodexCommit), nil }
	check("read codex Cargo.toml")
	t.Chdir(root)
	check("unable to locate")
}
