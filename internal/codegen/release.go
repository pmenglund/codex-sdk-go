package main

import (
	"crypto/sha256"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Both the official CLI export and the verified Git tree must have exactly
// the same regular files, relative names and contents.
func schemaDigest(dir string) (string, error) {
	h := sha256.New()
	count := 0
	err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		if !d.Type().IsRegular() || filepath.Ext(path) != ".json" {
			return fmt.Errorf("unexpected schema entry %s", path)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		name, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		fmt.Fprintf(h, "%s\x00%x\n", filepath.ToSlash(name), sha256.Sum256(data))
		count++
		return nil
	})
	if err != nil {
		return "", err
	}
	if count == 0 {
		return "", fmt.Errorf("no stable JSON schemas in %s", dir)
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}

func reportDelta(out io.Writer, label string, old, next []string) {
	fmt.Fprintf(out, "%s (%d -> %d)\n", label, len(old), len(next))
	delta := make(map[string]int)
	for _, s := range old {
		delta[s]--
	}
	for _, s := range next {
		delta[s]++
	}
	var lines []string
	for s, n := range delta {
		if n < 0 {
			lines = append(lines, "- "+s)
		}
		if n > 0 {
			lines = append(lines, "+ "+s)
		}
	}
	sort.Strings(lines)
	for _, line := range lines {
		fmt.Fprintln(out, line)
	}
}

// Use declarations, including struct tags and interface methods, so a preview
// still works while the handwritten adapters do not compile against new types.
func publicDeclarations(root string) ([]string, error) {
	var result []string
	for _, pkg := range []string{".", "protocol", "rpc"} {
		dir := filepath.Join(root, pkg)
		entries, err := os.ReadDir(dir)
		if err != nil {
			return nil, err
		}
		for _, e := range entries {
			name := e.Name()
			if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") || strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") {
				continue
			}
			f, err := parser.ParseFile(token.NewFileSet(), filepath.Join(dir, name), nil, parser.SkipObjectResolution)
			if err != nil {
				return nil, err
			}
			ast.FileExports(f)
			for _, decl := range f.Decls {
				if fn, ok := decl.(*ast.FuncDecl); ok {
					fn.Body = nil
				}
				text, err := formatNode(decl)
				if err != nil {
					return nil, err
				}
				result = append(result, f.Name.Name+" "+text)
			}
		}
	}
	return result, nil
}

func reviewRelease(out io.Writer, base, sdk, schemas, commit, version string) error {
	oldUnions, err := unionInventory(filepath.Join(base, "schemas"))
	if err != nil {
		return err
	}
	next, err := unionInventory(schemas)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "Union inventory sha256 %x\n", sha256.Sum256([]byte(strings.Join(next, "\n"))))
	reportDelta(out, "Canonical union schemas", oldUnions, next)
	previous, err := os.ReadFile(filepath.Join(base, "protocol", "types_gen.go"))
	if err != nil {
		return err
	}
	oldOpaque, err := opaqueGeneratedInterfaceInventory(map[string][]byte{"types_gen.go": previous})
	if err != nil {
		return err
	}
	// Diagnostics may include unapproved shapes. Keep them in an isolated
	// directory. Only the normal, fully validated generator writes SDK files.
	preview, err := os.MkdirTemp("", "codex-preview-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(preview)
	inspect := func(sources map[string][]byte) error {
		inventory, err := opaqueGeneratedInterfaceInventory(sources)
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "Opaque inventory sha256 %x\n", sha256.Sum256([]byte(strings.Join(inventory, "\n"))))
		reportDelta(out, "Opaque declarations", oldOpaque, inventory)
		return nil
	}
	if err := renderProtocol(schemas, preview, commit, version, inspect); err != nil {
		return err
	}
	if err := generateRPCStubs(schemas, preview, commit); err != nil {
		return err
	}
	for _, pkg := range []string{".", "protocol", "rpc"} {
		files, err := os.ReadDir(filepath.Join(sdk, pkg))
		if err != nil {
			return err
		}
		for _, entry := range files {
			name := entry.Name()
			if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") || strings.HasSuffix(name, "_gen.go") {
				continue
			}
			src, err := os.ReadFile(filepath.Join(sdk, pkg, name))
			if err != nil {
				return err
			}
			if err := os.WriteFile(filepath.Join(preview, pkg, name), src, 0600); err != nil {
				return err
			}
		}
	}
	before, err := publicDeclarations(base)
	if err != nil {
		return err
	}
	after, err := publicDeclarations(preview)
	if err != nil {
		return err
	}
	reportDelta(out, "Exported Go declarations", before, after)
	return nil
}
