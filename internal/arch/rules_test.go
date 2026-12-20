package arch

import (
	"fmt"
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

// forbiddenDeps scans <root>/internal and returns every violation of the
// forbidden-dependency list in docs/architecture.md that can be decided from
// imports alone (rules 1, 2, 3, 4, 5). modulePath is the Go module path. Test files may import
// test libraries (testify) in domain, so rule 1 skips *_test.go; rules 2-5 do not.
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
