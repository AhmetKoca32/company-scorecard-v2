package arch

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/build/constraint"
	"go/parser"
	"go/token"
	"io/fs"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

const integrationPrefix = "TestIntegration"

// testFuncs lists the Test*, Fuzz* and Example* functions of a _test.go file and
// whether the file carries the integration build tag.
func testFuncs(path string, src any) (names []string, tagged bool, err error) {
	f, err := parser.ParseFile(token.NewFileSet(), path, src, parser.ParseComments)
	if err != nil {
		return nil, false, err
	}
	for _, cg := range f.Comments {
		if cg.End() > f.Package {
			break
		}
		for _, c := range cg.List {
			if !constraint.IsGoBuild(c.Text) {
				continue
			}
			expr, perr := constraint.Parse(c.Text)
			if perr != nil {
				return nil, false, perr
			}
			// tagged means: the file is compiled only with the integration tag
			// (satisfied with it, not without it); `!integration` is not tagged.
			with := expr.Eval(func(tag string) bool { return tag == "integration" })
			without := expr.Eval(func(string) bool { return false })
			tagged = with && !without
		}
	}
	for _, d := range f.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok || fn.Recv != nil {
			continue
		}
		if fn.Name.Name == "TestMain" {
			continue // a hook, not a test: `go test -list` never shows it
		}
		for _, pre := range []string{"Test", "Fuzz", "Example"} {
			if rest, ok := strings.CutPrefix(fn.Name.Name, pre); ok && (rest == "" || rest[0] < 'a' || rest[0] > 'z') {
				names = append(names, fn.Name.Name)
			}
		}
	}
	return names, tagged, nil
}

// selectorViolations enforces the two-speed selector contract: a tagged file
// holds only TestIntegration* tests; an untagged file holds none.
func selectorViolations(path string, src any) ([]string, error) {
	names, tagged, err := testFuncs(path, src)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, n := range names {
		isInt := strings.HasPrefix(n, integrationPrefix)
		switch {
		case tagged && !isInt:
			out = append(out, fmt.Sprintf("%s: %s is in an integration-tagged file but is not named %s*", path, n, integrationPrefix))
		case !tagged && isInt:
			out = append(out, fmt.Sprintf("%s: %s is named %s* but the file has no //go:build integration tag", path, n, integrationPrefix))
		}
	}
	return out, nil
}

func repoRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	return root
}

func walkTests(t *testing.T, root string, fn func(path string)) {
	t.Helper()
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && (d.Name() == "node_modules" || d.Name() == "testdata" || d.Name() == ".git") {
			return filepath.SkipDir
		}
		if !d.IsDir() && strings.HasSuffix(path, "_test.go") {
			fn(path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// TestSelectorGuard fails when a test would match no selector.
func TestSelectorGuard(t *testing.T) {
	var bad []string
	walkTests(t, repoRoot(t), func(path string) {
		v, err := selectorViolations(path, nil)
		if err != nil {
			t.Fatal(err)
		}
		bad = append(bad, v...)
	})
	if len(bad) > 0 {
		t.Fatalf("selector violations:\n%s", strings.Join(bad, "\n"))
	}
}

func TestSelectorGuardFixture(t *testing.T) {
	cases := []struct {
		name, src string
		want      int
	}{
		{"tagged wrong name", "//go:build integration\n\npackage x\nimport \"testing\"\nfunc TestWrong(t *testing.T) {}\n", 1},
		{"tagged wrong fuzz", "//go:build integration\n\npackage x\nimport \"testing\"\nfunc FuzzIt(f *testing.F) {}\n", 1},
		{"untagged integration name", "package x\nimport \"testing\"\nfunc TestIntegrationX(t *testing.T) {}\n", 1},
		{"not-integration tag is untagged", "//go:build !integration\n\npackage x\nimport \"testing\"\nfunc TestIntegrationX(t *testing.T) {}\n", 1},
		{"other tag containing the word is untagged", "//go:build integration_foo\n\npackage x\nimport \"testing\"\nfunc TestPlain(t *testing.T) {}\n", 0},
		{"TestMain is a hook", "//go:build integration\n\npackage x\nimport \"testing\"\nfunc TestMain(m *testing.M) {}\nfunc TestIntegrationX(t *testing.T) {}\n", 0},
		{"tagged ok", "//go:build integration\n\npackage x\nimport \"testing\"\nfunc TestIntegrationX(t *testing.T) {}\nfunc helper() {}\n", 0},
		{"untagged ok", "package x\nimport \"testing\"\nfunc TestPlain(t *testing.T) {}\nfunc Testing() {}\n", 0},
	}
	for _, c := range cases {
		got, err := selectorViolations("x_test.go", c.src)
		if err != nil {
			t.Fatal(c.name, err)
		}
		if len(got) != c.want {
			t.Errorf("%s: want %d violations, got %v", c.name, c.want, got)
		}
	}
}

// listed runs `go test -list` and returns "pkg:Name" entries.
func listed(t *testing.T, root string, args ...string) map[string]bool {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "go", append([]string{"test", "-count=1"}, args...)...)
	cmd.Dir = root
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go test %v: %v\n%s", args, err, stderr.String())
	}
	set := map[string]bool{}
	var pending []string
	for _, line := range strings.Split(string(out), "\n") {
		fields := strings.Fields(line)
		switch {
		case len(fields) >= 2 && (fields[0] == "ok" || fields[0] == "?"):
			for _, n := range pending {
				set[fields[1]+":"+n] = true
			}
			pending = nil
		case len(fields) == 1 && !strings.HasPrefix(line, " "):
			pending = append(pending, fields[0])
		}
	}
	return set
}

// TestSelectorPartition proves fast ∪ full-only = every Test function and that
// the two sets do not overlap.
func TestSelectorPartition(t *testing.T) {
	if testing.Short() {
		t.Skip("spawns go test")
	}
	root := repoRoot(t)
	fast := listed(t, root, "-list", "^Test", "./...")
	full := listed(t, root, "-tags", "integration", "-list", "^"+integrationPrefix, "./...")
	all := map[string]bool{}
	walkTests(t, root, func(path string) {
		names, _, err := testFuncs(path, nil)
		if err != nil {
			t.Fatal(err)
		}
		dir, _ := filepath.Rel(root, filepath.Dir(path))
		pkg := "github.com/AhmetKoca32/company-scorecard-v2"
		if dir != "." {
			pkg += "/" + filepath.ToSlash(dir)
		}
		for _, n := range names {
			if strings.HasPrefix(n, "Test") {
				all[pkg+":"+n] = true
			}
		}
	})
	var missing, overlap []string
	for k := range all {
		if !fast[k] && !full[k] {
			missing = append(missing, k)
		}
	}
	for k := range fast {
		if full[k] {
			overlap = append(overlap, k)
		}
	}
	sort.Strings(missing)
	sort.Strings(overlap)
	if len(missing) > 0 || len(overlap) > 0 {
		t.Fatalf("selector partition broken: matched by no selector %v; matched by both %v", missing, overlap)
	}
	if len(fast)+len(full) != len(all) {
		t.Fatalf("fast (%d) + full-only (%d) != all (%d)", len(fast), len(full), len(all))
	}
}
