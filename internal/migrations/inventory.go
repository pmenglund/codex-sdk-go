package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
)

type declaration struct {
	deprecated bool
	inline     bool
}

type inventory map[string]declaration

func (inv inventory) scan(dir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") || strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") {
			continue
		}
		f, err := parser.ParseFile(token.NewFileSet(), filepath.Join(dir, name), nil, parser.ParseComments|parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		add := func(owner string, id *ast.Ident, docs ...*ast.CommentGroup) {
			if id == nil || !id.IsExported() {
				return
			}
			key := f.Name.Name + "." + owner + id.Name
			d := inv[key]
			for _, doc := range docs {
				if doc == nil {
					continue
				}
				for line := range strings.SplitSeq(doc.Text(), "\n") {
					if strings.HasPrefix(line, "Deprecated:") {
						d.deprecated = true
					}
				}
				for _, c := range doc.List {
					if strings.TrimSpace(c.Text) == "//go:fix inline" {
						d.inline = true
					}
				}
			}
			inv[key] = d
		}
		for _, decl := range f.Decls {
			switch d := decl.(type) {
			case *ast.FuncDecl:
				owner := ""
				if d.Recv != nil {
					id := typeName(d.Recv.List[0].Type)
					if id == nil || !id.IsExported() {
						continue
					}
					owner = id.Name + "."
				}
				add(owner, d.Name, d.Doc)
			case *ast.GenDecl:
				for _, spec := range d.Specs {
					switch s := spec.(type) {
					case *ast.ValueSpec:
						for _, id := range s.Names {
							add("", id, d.Doc, s.Doc)
						}
					case *ast.TypeSpec:
						if !s.Name.IsExported() {
							continue
						}
						add("", s.Name, d.Doc, s.Doc)
						var fields *ast.FieldList
						switch typ := s.Type.(type) {
						case *ast.StructType:
							fields = typ.Fields
						case *ast.InterfaceType:
							fields = typ.Methods
						default:
							continue
						}
						_, isStruct := s.Type.(*ast.StructType)
						for _, field := range fields.List {
							if len(field.Names) == 0 && isStruct {
								add(s.Name.Name+".", typeName(field.Type), field.Doc)
							}
							for _, id := range field.Names {
								add(s.Name.Name+".", id, field.Doc)
							}
						}
					}
				}
			}
		}
	}
	return nil
}

func typeName(expr ast.Expr) *ast.Ident {
	switch x := expr.(type) {
	case *ast.Ident:
		return x
	case *ast.SelectorExpr:
		return x.Sel
	case *ast.StarExpr:
		return typeName(x.X)
	case *ast.IndexExpr:
		return typeName(x.X)
	case *ast.IndexListExpr:
		return typeName(x.X)
	case *ast.ParenExpr:
		return typeName(x.X)
	}
	return nil
}

func validate(groups []group, api inventory) error {
	seen := map[string]bool{}
	for _, g := range groups {
		if g.Title == "" || g.Guidance == "" || len(g.Symbols) == 0 || (g.Method != "manual" && g.Method != "go_fix") {
			return fmt.Errorf("invalid migration group %q", g.Title)
		}
		if g.Since != pending && !validTag(g.Since) {
			return fmt.Errorf("%s: invalid SDK tag %q", g.Title, g.Since)
		}
		if g.Removed != "" && !validTag(g.Removed) {
			return fmt.Errorf("%s: invalid removal tag %q", g.Title, g.Removed)
		}
		for _, m := range g.Symbols {
			if seen[m.From] {
				return fmt.Errorf("duplicate migration for %s", m.From)
			}
			seen[m.From] = true
			d, exists := api[m.From]
			if g.Removed != "" {
				if exists || g.Since == pending || compare(g.Since, g.Removed) >= 0 {
					return fmt.Errorf("%s: invalid removal in %s", m.From, g.Removed)
				}
				continue
			}
			if !exists || !d.deprecated {
				return fmt.Errorf("%s: expected a deprecated public declaration", m.From)
			}
			if d.inline != (g.Method == "go_fix") {
				return fmt.Errorf("%s: //go:fix inline directive disagrees with %s", m.From, g.Method)
			}
			if _, ok := api[m.To]; (m.To != "" || d.inline) && (!ok || m.To == m.From) {
				return fmt.Errorf("%s: invalid replacement %q", m.From, m.To)
			}
		}
	}
	for key, d := range api {
		if (d.deprecated || d.inline) && !seen[key] {
			return fmt.Errorf("%s: missing migration in %s", key, registryPath)
		}
	}
	return nil
}
