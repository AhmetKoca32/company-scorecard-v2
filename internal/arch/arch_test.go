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

// TestScorecardOnlyReads proves rule 6 on synthetic files: a listed name passes, everything else of
// another module's app package is reported, however it is imported.
func TestScorecardOnlyReads(t *testing.T) {
	const id = modulePath + "/internal/identity/app"
	for _, c := range []struct {
		name, src, want string // want: the reported name, "" for a clean file
	}{
		{"listed names", "import \"" + id + "\"\nvar _ app.SessionView\nvar _ app.HeaderView\nvar _ = app.ErrNotFound", ""},
		{"listed name through an alias", "import identity \"" + id + "\"\nvar _ identity.HeaderView", ""},
		{"the service", "import \"" + id + "\"\nvar _ *app.Service", "app.Service"},
		{"the service through an alias", "import identity \"" + id + "\"\nvar _ *identity.Service", "app.Service"},
		{"a command's input", "import \"" + id + "\"\nvar _ app.LoginInput", "app.LoginInput"},
		{"a dot import", "import . \"" + id + "\"\nvar _ HeaderView", "app.. "},
		{"the open total of quotes", "import \"" + modulePath + "/internal/quotes/app\"\nvar _ app.OpenTotal", ""},
		{"a command of quotes", "import \"" + modulePath + "/internal/quotes/app\"\nvar _ app.OpenQuoteInput", "quotes/app.OpenQuoteInput"},
		{"a name of quotes not on its list", "import \"" + modulePath + "/internal/quotes/app\"\nvar _ app.Quote", "quotes/app.Quote"},
		{"a module with no list", "import \"" + modulePath + "/internal/jobs/app\"\nvar _ app.Worker", "jobs/app.Worker"},
	} {
		root := t.TempDir()
		write(t, root, "internal/scorecard/infra/a.go", "package infra\n"+c.src+"\n")
		got, err := forbiddenDeps(root, modulePath)
		if err != nil {
			t.Fatal(err)
		}
		all := strings.Join(got, "\n")
		if c.want == "" && len(got) != 0 {
			t.Errorf("%s: want clean, got %s", c.name, all)
		}
		if c.want != "" && (!strings.Contains(all, "rule 6:") || !strings.Contains(all, c.want)) {
			t.Errorf("%s: want rule 6 on %q, got %q", c.name, c.want, all)
		}
	}
	// the rule binds scorecard, not the others
	root := t.TempDir()
	write(t, root, "internal/jobs/infra/a.go", "package infra\nimport \""+id+"\"\nvar _ *app.Service\n")
	if got, err := forbiddenDeps(root, modulePath); err != nil || len(got) != 0 {
		t.Errorf("another module: want clean, got %v (%v)", got, err)
	}
}
