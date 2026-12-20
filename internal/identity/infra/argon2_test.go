package infra

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/AhmetKoca32/company-scorecard-v2/internal/identity/app"
)

var fastParams = Argon2Params{MemoryKiB: 8, Time: 1, Threads: 1}

func TestHashIsArgon2id(t *testing.T) {
	a, err := NewArgon2(fastParams, 2)
	if err != nil {
		t.Fatal(err)
	}
	h, err := a.Hash(t.Context(), "correct horse battery")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(h, "$argon2id$v=19$m=8,t=1,p=1$") || strings.Contains(h, "correct horse") {
		t.Fatalf("not a PHC argon2id hash: %q", h)
	}
	if ok, err := a.Verify(t.Context(), "correct horse battery", h); err != nil || !ok {
		t.Fatalf("verify right password: %v %v", ok, err)
	}
	if ok, _ := a.Verify(t.Context(), "wrong password!!", h); ok {
		t.Fatal("wrong password verified")
	}
	h2, _ := a.Hash(t.Context(), "correct horse battery")
	if h == h2 {
		t.Fatal("salt must differ per hash")
	}
}

func TestVerifyRejectsMalformed(t *testing.T) {
	a, _ := NewArgon2(fastParams, 1)
	for _, bad := range []string{"", "plain", "$argon2i$v=19$m=8,t=1,p=1$AA$AA", "$argon2id$v=19$m=x$AA$AA", "$argon2id$v=18$m=8,t=1,p=1$AA$AA"} {
		if _, err := a.Verify(t.Context(), "x", bad); err == nil {
			t.Errorf("%q should be rejected", bad)
		}
	}
}

func TestDummyHashUsesLiveParameters(t *testing.T) {
	a, _ := NewArgon2(Argon2Params{MemoryKiB: 16, Time: 2, Threads: 1}, 1)
	if !strings.HasPrefix(a.DummyHash(), "$argon2id$v=19$m=16,t=2,p=1$") {
		t.Fatalf("dummy hash parameters differ: %q", a.DummyHash())
	}
}

func TestConcurrencyLimitReturnsBusy(t *testing.T) {
	a, _ := NewArgon2(fastParams, 1)
	a.sem <- struct{}{} // the only slot is taken
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancel()
	if _, err := a.Hash(ctx, "x"); !errors.Is(err, app.ErrBusy) {
		t.Fatalf("want ErrBusy, got %v", err)
	}
	<-a.sem
	if _, err := a.Hash(t.Context(), "x"); err != nil {
		t.Fatalf("slot freed: %v", err)
	}
}
