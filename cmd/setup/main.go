// Command setup creates organizations and accounts and disables accounts. There is no sign-up
// screen: the company administrator is set up here. Passwords are read from standard input,
// never from arguments, so they stay out of shell history and process listings.
package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"

	"github.com/AhmetKoca32/company-scorecard-v2/internal/identity/app"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/identity/domain"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/identity/infra"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/platform/config"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/platform/db"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/platform/migrate"
	"github.com/AhmetKoca32/company-scorecard-v2/migrations"
)

const usage = `usage:
  setup org create --name <name>
  setup user create --org <org-id> --email <email> --name <name> --role <owner|sales|finance|viewer>   (password on stdin)
  setup user disable --email <email>`

// Admin is what the commands need from storage; the PostgreSQL store satisfies it.
type Admin interface {
	CreateOrganization(ctx context.Context, name string) (string, error)
	CreateUser(ctx context.Context, u domain.User) error
	Disable(ctx context.Context, email string) error
}

// Hasher makes the stored password hash.
type Hasher interface {
	Hash(ctx context.Context, password string) (string, error)
}

// Normalizer is the same e-mail normalization login uses.
type Normalizer interface{ Normalize(email string) string }

// Env is everything run depends on, so tests can fake it.
type Env struct {
	Admin  Admin
	Hasher Hasher
	Norm   Normalizer
	Stdin  io.Reader
	Stdout io.Writer
}

var uuidRe = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, usage)
		os.Exit(2)
	}
	ctx := context.Background()
	env, closeFn, err := open(ctx)
	if err != nil {
		fmt.Fprintln(os.Stderr, "setup:", err)
		os.Exit(1)
	}
	err = run(ctx, env, os.Args[1:])
	closeFn()
	if err != nil {
		fmt.Fprintln(os.Stderr, "setup:", err)
		os.Exit(1)
	}
}

// open connects, applies migrations and builds the production Env.
func open(ctx context.Context) (Env, func(), error) {
	adminURL, err := config.LoadAdmin(os.LookupEnv)
	if err != nil {
		return Env{}, nil, err
	}
	mem, t, th, err := config.LoadArgon2(os.LookupEnv)
	if err != nil {
		return Env{}, nil, err
	}
	pool, err := db.Open(ctx, adminURL)
	if err != nil {
		return Env{}, nil, err
	}
	if err := migrate.Up(ctx, pool.Pool, migrations.FS); err != nil {
		pool.Close()
		return Env{}, nil, err
	}
	// The setup tool writes users and disables them with the owner's privileges. As the runtime role
	// it would change nothing and say so late, so a pool that is not the owner's is refused here.
	if err := db.CheckAdminRole(ctx, pool); err != nil {
		pool.Close()
		return Env{}, nil, err
	}
	hasher, err := infra.NewArgon2(infra.Argon2Params{MemoryKiB: mem, Time: t, Threads: th}, 1)
	if err != nil {
		pool.Close()
		return Env{}, nil, err
	}
	// The digester only serves login throttling; setup never uses it, so a throwaway key is fine.
	store := infra.NewPostgres(pool.Pool, infra.IDs{}, infra.NewDigester(make([]byte, 32)))
	return Env{Admin: store, Hasher: hasher, Norm: infra.EmailNormalizer{}, Stdin: os.Stdin, Stdout: os.Stdout}, pool.Close, nil
}

func flags(args []string, names ...string) (map[string]string, error) {
	out := map[string]string{}
	for i := 0; i < len(args); i++ {
		name := strings.TrimPrefix(args[i], "--")
		if name == args[i] || i+1 >= len(args) {
			return nil, errors.New("bad arguments\n" + usage)
		}
		known := false
		for _, n := range names {
			known = known || n == name
		}
		if !known {
			return nil, fmt.Errorf("unknown flag --%s\n%s", name, usage)
		}
		out[name] = args[i+1]
		i++
	}
	for _, n := range names {
		if out[n] == "" {
			return nil, fmt.Errorf("--%s is required\n%s", n, usage)
		}
	}
	return out, nil
}

func run(ctx context.Context, env Env, args []string) error {
	if len(args) < 2 {
		return errors.New(usage)
	}
	switch args[0] + " " + args[1] {
	case "org create":
		f, err := flags(args[2:], "name")
		if err != nil {
			return err
		}
		name := strings.TrimSpace(f["name"])
		if name == "" || len([]rune(name)) > 200 {
			return errors.New("organization name must be 1-200 characters")
		}
		id, err := env.Admin.CreateOrganization(ctx, name)
		if err != nil {
			return err
		}
		_, _ = fmt.Fprintln(env.Stdout, id)
		return nil
	case "user create":
		return createUser(ctx, env, args[2:])
	case "user disable":
		f, err := flags(args[2:], "email")
		if err != nil {
			return err
		}
		if err := env.Admin.Disable(ctx, env.Norm.Normalize(f["email"])); err != nil {
			if errors.Is(err, app.ErrNotFound) {
				return errors.New("no such user")
			}
			return err
		}
		return nil
	}
	return errors.New(usage)
}

func createUser(ctx context.Context, env Env, args []string) error {
	f, err := flags(args, "org", "email", "name", "role")
	if err != nil {
		return err
	}
	if !uuidRe.MatchString(f["org"]) {
		return errors.New("unknown organization")
	}
	if err := domain.ValidateEmail(f["email"]); err != nil {
		return fmt.Errorf("invalid e-mail: %w", err)
	}
	name, err := domain.ValidateName(f["name"])
	if err != nil {
		return errors.New("name must be 1-200 characters without control characters")
	}
	role, err := domain.ParseRole(f["role"])
	if err != nil {
		return err
	}
	// The password is checked before anything is written; its text never appears in an error.
	pw, err := bufio.NewReader(env.Stdin).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return fmt.Errorf("read password: %w", err)
	}
	pw = strings.TrimRight(pw, "\r\n")
	if err := domain.ValidateNewPassword(pw); err != nil {
		return fmt.Errorf("invalid password: %w", err)
	}
	hash, err := env.Hasher.Hash(ctx, pw)
	if err != nil {
		return fmt.Errorf("hash password: %w", err)
	}
	u := domain.User{OrganizationID: f["org"], Email: env.Norm.Normalize(f["email"]), Name: name, PasswordHash: hash, Role: role}
	switch err := env.Admin.CreateUser(ctx, u); {
	case errors.Is(err, app.ErrEmailTaken):
		return errors.New("e-mail is already registered")
	case errors.Is(err, app.ErrOrgNotFound):
		return errors.New("unknown organization")
	case err != nil:
		return err
	}
	return nil
}
