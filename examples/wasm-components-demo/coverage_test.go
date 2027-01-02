//go:build !(js && wasm)

package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// these draw nothing a sighted visitor can see
var invisible = []string{"AccessibleText", "Announcer", "ContextProvider", "TypingLive"}

func componentNames(t *testing.T) []string {
	files, err := filepath.Glob("../../components/*.go")
	if err != nil || len(files) == 0 {
		t.Fatal("no component sources", err)
	}
	var names []string
	for _, path := range files {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || !fn.Name.IsExported() || fn.Type.Results == nil || len(fn.Type.Results.List) != 1 {
				continue
			}
			if result, ok := fn.Type.Results.List[0].Type.(*ast.SelectorExpr); ok && result.Sel.Name == "Node" {
				name := fn.Name.Name
				if fn.Recv != nil {
					receiver := fn.Recv.List[0].Type
					if star, ok := receiver.(*ast.StarExpr); ok {
						receiver = star.X
					}
					owner, ok := receiver.(*ast.Ident)
					if !ok || !owner.IsExported() {
						continue
					}
					name = "New" + owner.Name
				}
				names = append(names, name)
			}
		}
	}
	return names
}

func TestGalleryShowsEveryVisibleComponent(t *testing.T) {
	paths, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	var source strings.Builder
	for _, path := range paths {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		source.Write(b)
	}
	for _, name := range componentNames(t) {
		if slices.Contains(invisible, name) {
			continue
		}
		if !regexp.MustCompile(`components\.` + name + `\b`).MatchString(source.String()) {
			t.Errorf("components.%s is not in the gallery", name)
		}
	}
}
