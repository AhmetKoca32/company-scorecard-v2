package arch

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// isStdlib reports whether an import path belongs to the Go standard library
// (its first element has no dot).
func isStdlib(path string) bool {
	first, _, _ := strings.Cut(path, "/")
	return !strings.Contains(first, ".")
}

// layerOf splits "<module>/<layer>/..." (relative to internal/) into parts.
// ok is false for paths that are not inside a module layer (platform, arch, ...).
func layerOf(rel string) (module, layer string, ok bool) {
	parts := strings.Split(filepath.ToSlash(rel), "/")
	if len(parts) < 2 {
		return "", "", false
	}
	switch parts[1] {
	case "domain", "app", "infra", "http":
		return parts[0], parts[1], true
	}
	return "", "", false
}

// scorecardMayUse is the reviewed list of names scorecard may use of another module's app package
// (rule 6: it never calls a writing command). A name not listed is refused, a whole Service included.
// Known limit: a narrow interface written only with standard types, such as
// Logout(ctx, string, string) error, names nothing of the other package and is not caught.
var scorecardMayUse = map[string]map[string]bool{
	"identity": {"SessionView": true, "HeaderView": true, "ErrNotFound": true},
	"quotes":   {"OpenTotal": true},
}

// usedNames lists the names a file uses of the package it imports as importPath. A dot import cannot
// be told apart from the file's own names, so it is returned as ".", which no list allows.
func usedNames(path, importPath string) ([]string, error) {
	f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
	if err != nil {
		return nil, err
	}
	locals := map[string]bool{}
	for _, imp := range f.Imports {
		if ip, _ := strconv.Unquote(imp.Path.Value); ip != importPath {
			continue
		}
		switch {
		case imp.Name == nil:
			locals[importPath[strings.LastIndex(importPath, "/")+1:]] = true
		case imp.Name.Name == ".":
			return []string{"."}, nil
		default:
			locals[imp.Name.Name] = true
		}
	}
	seen := map[string]bool{}
	var out []string
	ast.Inspect(f, func(n ast.Node) bool {
		if sel, ok := n.(*ast.SelectorExpr); ok {
			if x, ok := sel.X.(*ast.Ident); ok && locals[x.Name] && !seen[sel.Sel.Name] {
				seen[sel.Sel.Name] = true
				out = append(out, sel.Sel.Name)
			}
		}
		return true
	})
	return out, nil
}

// forbiddenDeps scans <root>/internal and returns every violation of the
// forbidden-dependency list in docs/architecture.md that can be decided from
// imports, and for rule 6 the imported names, alone (rules 1, 2, 3, 4, 5, 6). modulePath is the Go module path. Test files may import
// test libraries (testify) in domain, so rule 1 skips *_test.go; rules 2-6 do not.
func forbiddenDeps(root, modulePath string) ([]string, error) {
	internal := filepath.Join(root, "internal")
	var out []string
	err := filepath.WalkDir(internal, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			if os.IsNotExist(err) {
				return nil
			}
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") {
			return nil
		}
		rel, _ := filepath.Rel(internal, filepath.Dir(path))
		mod, layer, ok := layerOf(rel)
		if !ok {
			return nil
		}
		f, perr := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if perr != nil {
			return perr
		}
		for _, imp := range f.Imports {
			ip, _ := strconv.Unquote(imp.Path.Value)
			report := func(rule int, why string) {
				out = append(out, fmt.Sprintf("%s: imports %s — rule %d: %s", filepath.ToSlash(strings.TrimPrefix(path, root+string(filepath.Separator))), ip, rule, why))
			}
			if layer == "domain" && !isStdlib(ip) && !strings.HasSuffix(path, "_test.go") {
				report(1, "domain imports only the standard library")
			}
			target, inModule := strings.CutPrefix(ip, modulePath+"/internal/")
			if !inModule {
				continue
			}
			tmod, tlayer, tok := layerOf(target)
			if !tok {
				continue
			}
			if tmod != mod {
				if mod == "scorecard" && tlayer == "app" {
					names, nerr := usedNames(path, ip)
					if nerr != nil {
						return nerr
					}
					for _, n := range names {
						if !scorecardMayUse[tmod][n] {
							report(6, "scorecard only reads; "+tmod+"/app."+n+" is not on its list")
						}
					}
				}
				if tlayer != "app" {
					report(4, "a module may not import another module's "+tlayer)
				}
				if mod == "publicquote" && tmod == "identity" {
					report(5, "publicquote may not import identity")
				}
				continue
			}
			if layer == "app" && tlayer == "infra" {
				report(2, "app never imports infra")
			}
			if layer == "http" && tlayer != "app" {
				report(3, "http calls only app")
			}
		}
		return nil
	})
	sort.Strings(out)
	return out, err
}
