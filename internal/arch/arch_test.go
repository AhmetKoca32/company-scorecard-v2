package arch

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const modulePath = "github.com/AhmetKoca32/company-scorecard-v2"

func write(t *testing.T, root, rel, src string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestForbiddenDependencies runs the architecture rules on the real repository.
func TestForbiddenDependencies(t *testing.T) {
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	got, err := forbiddenDeps(root, modulePath)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) > 0 {
		t.Fatalf("forbidden dependencies:\n%s", strings.Join(got, "\n"))
	}
}

// TestForbiddenDependencyFixture proves the rules fail on synthetic violations.
func TestForbiddenDependencyFixture(t *testing.T) {
	root := t.TempDir()
	write(t, root, "internal/quotes/domain/q.go", "package domain\nimport _ \"github.com/jackc/pgx/v5\"\n")
	write(t, root, "internal/quotes/app/a.go", "package app\nimport _ \""+modulePath+"/internal/quotes/infra\"\n")
	write(t, root, "internal/quotes/http/h.go", "package http\nimport _ \""+modulePath+"/internal/quotes/domain\"\n")
	write(t, root, "internal/jobs/app/a.go", "package app\nimport _ \""+modulePath+"/internal/quotes/domain\"\n")
	write(t, root, "internal/publicquote/app/a.go", "package app\nimport _ \""+modulePath+"/internal/identity/app\"\n")
	write(t, root, "internal/identity/domain/ok_test.go", "package domain\nimport _ \"github.com/stretchr/testify/require\"\n")
	write(t, root, "internal/identity/domain/ok.go", "package domain\nimport _ \"time\"\n")
	got, err := forbiddenDeps(root, modulePath)
	if err != nil {
		t.Fatal(err)
	}
	for _, rule := range []string{"rule 1", "rule 2", "rule 3", "rule 4", "rule 5"} {
		found := false
		for _, g := range got {
			if strings.Contains(g, rule+":") {
				found = true
			}
		}
		if !found {
			t.Errorf("%s not reported; got:\n%s", rule, strings.Join(got, "\n"))
		}
	}
	for _, g := range got {
		if strings.Contains(g, "identity/domain") {
			t.Errorf("clean file reported: %s", g)
		}
	}
}
