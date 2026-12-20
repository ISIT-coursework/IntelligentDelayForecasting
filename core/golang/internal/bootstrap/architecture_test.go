package bootstrap

import (
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestArchitecture(t *testing.T) {
	err := filepath.WalkDir("..", func(path string, d fs.DirEntry, e error) error {
		if e != nil {
			return e
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		f, e := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if e != nil {
			return e
		}
		for _, i := range f.Imports {
			p, e := strconv.Unquote(i.Path.Value)
			if e != nil {
				return e
			}
			if strings.Contains(path, "/platform/") && strings.Contains(p, "/internal/modules/") {
				t.Errorf("%s -> %s", path, p)
			}
			if strings.Contains(path, "/modules/") {
				parts := strings.Split(strings.Split(path, "/modules/")[1], "/")
				if _, target, ok := strings.Cut(p, "/internal/modules/"); ok && !strings.HasPrefix(target, parts[0]+"/") && !strings.HasSuffix(target, "/facade") {
					t.Errorf("%s -> %s", path, p)
				}
				if (parts[1] == "app" || parts[1] == "domain") && (strings.Contains(p, "/gen/") || strings.Contains(p, "/adapters/") || strings.Contains(p, "/transport/")) {
					t.Errorf("%s -> %s", path, p)
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
