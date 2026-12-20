package main

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/AhmetKoca32/company-scorecard-v2/internal/identity/app"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/identity/domain"
)

const org = "01890000-0000-7000-8000-000000000001"

type fakeAdmin struct {
	created  []domain.User
	orgs     []string
	disabled []string
	taken    bool
	noOrg    bool
	noUser   bool
}

func (f *fakeAdmin) CreateOrganization(_ context.Context, name string) (string, error) {
	f.orgs = append(f.orgs, name)
	return org, nil
}

func (f *fakeAdmin) CreateUser(_ context.Context, u domain.User) error {
	switch {
	case f.taken:
		return app.ErrEmailTaken
	case f.noOrg:
		return app.ErrOrgNotFound
	}
	f.created = append(f.created, u)
	return nil
}

func (f *fakeAdmin) Disable(_ context.Context, email string) error {
	if f.noUser {
		return app.ErrNotFound
	}
	f.disabled = append(f.disabled, email)
	return nil
}

type fakeHasher struct{}

func (fakeHasher) Hash(_ context.Context, p string) (string, error) { return "hash-of-" + p, nil }

type lower struct{}

func (lower) Normalize(e string) string { return strings.ToLower(e) }

func exec(a *fakeAdmin, stdin string, args ...string) (string, error) {
	var out bytes.Buffer
	err := run(context.Background(), Env{Admin: a, Hasher: fakeHasher{}, Norm: lower{}, Stdin: strings.NewReader(stdin), Stdout: &out}, args)
	return out.String(), err
}

func TestSetupRejects(t *testing.T) {
	good := []string{"user", "create", "--org", org, "--email", "Ali@Example.com", "--name", "Ali Veli", "--role", "sales"}
	with := func(i int, v string) []string {
		c := append([]string(nil), good...)
		c[i] = v
		return c
	}
	cases := []struct {
		name  string
		admin *fakeAdmin
		stdin string
		args  []string
		want  string
	}{
		{"short password", &fakeAdmin{}, "short-pass\n", good, "password"},
		{"empty password", &fakeAdmin{}, "", good, "password"},
		{"invalid role", &fakeAdmin{}, "a-long-enough-pass\n", with(9, "admin"), "role"},
		{"blank name", &fakeAdmin{}, "a-long-enough-pass\n", with(7, "   "), "name"},
		{"name with control character", &fakeAdmin{}, "a-long-enough-pass\n", with(7, "Ali\x00Veli"), "name"},
		{"missing name", &fakeAdmin{}, "a-long-enough-pass\n", []string{"user", "create", "--org", org, "--email", "a@example.com", "--role", "sales"}, "--name is required"},
		{"invalid e-mail", &fakeAdmin{}, "a-long-enough-pass\n", with(5, "not-an-email"), "e-mail"},
		{"org id not an id", &fakeAdmin{}, "a-long-enough-pass\n", with(3, "nope"), "unknown organization"},
		{"unknown org", &fakeAdmin{noOrg: true}, "a-long-enough-pass\n", good, "unknown organization"},
		{"duplicate e-mail", &fakeAdmin{taken: true}, "a-long-enough-pass\n", good, "already registered"},
		{"disable unknown", &fakeAdmin{noUser: true}, "", []string{"user", "disable", "--email", "x@example.com"}, "no such user"},
		{"missing flag", &fakeAdmin{}, "", []string{"user", "disable"}, "--email is required"},
		{"empty org name", &fakeAdmin{}, "", []string{"org", "create", "--name", "  "}, "organization name"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := exec(c.admin, c.stdin, c.args...)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("want an error containing %q, got %v", c.want, err)
			}
			if strings.Contains(err.Error(), "a-long-enough-pass") || strings.Contains(err.Error(), "short-pass") {
				t.Fatalf("the password leaked into the error: %v", err)
			}
			if len(c.admin.created) != 0 {
				t.Fatal("nothing may be stored after a rejection")
			}
		})
	}
}

func TestSetupCreatesAndDisables(t *testing.T) {
	a := &fakeAdmin{}
	out, err := exec(a, "", "org", "create", "--name", " Acme ")
	if err != nil || strings.TrimSpace(out) != org || a.orgs[0] != "Acme" {
		t.Fatalf("org create: %q %v %v", out, err, a.orgs)
	}
	if _, err := exec(a, "a-long-enough-pass\n", "user", "create", "--org", org, "--email", "Ali@Example.com", "--name", "  Ali Veli ", "--role", "owner"); err != nil {
		t.Fatal(err)
	}
	u := a.created[0]
	if u.Email != "ali@example.com" || u.Name != "Ali Veli" || u.Role != domain.RoleOwner || u.PasswordHash != "hash-of-a-long-enough-pass" {
		t.Fatalf("stored user: %+v", u)
	}
	if _, err := exec(a, "", "user", "disable", "--email", "ALI@example.com"); err != nil || a.disabled[0] != "ali@example.com" {
		t.Fatalf("disable: %v %v", err, a.disabled)
	}
}
