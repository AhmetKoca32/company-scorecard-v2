package infra

import "testing"

func TestNormalizeEmail(t *testing.T) {
	n := EmailNormalizer{}
	cases := []struct{ in, want string }{
		{"Ali@Example.COM", "ali@example.com"},
		{"  ali@example.com ", "ali@example.com"},
		{"IŞIK@example.com", "işik@example.com"}, // locale-independent: I -> i, dotless ı is not touched
		{"ışık@example.com", "ışık@example.com"},
		{"Straße@example.com", "strasse@example.com"},
		{"ＡＬＩ@example.com", "ali@example.com"}, // fullwidth letters fold under NFKC
	}
	for _, c := range cases {
		if got := n.Normalize(c.in); got != c.want {
			t.Errorf("Normalize(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestNormalizeEmailIdempotent(t *testing.T) {
	n := EmailNormalizer{}
	for _, in := range []string{"İstanbul@x.com", "ŞİRKET@x.com", "ÇAĞRI@x.com", "ß@x.com"} {
		once := n.Normalize(in)
		if twice := n.Normalize(once); twice != once {
			t.Errorf("not idempotent for %q: %q then %q", in, once, twice)
		}
	}
}

func TestNormalizeEmailCaseVariantsMatch(t *testing.T) {
	n := EmailNormalizer{}
	if n.Normalize("Ali.Veli@Example.com") != n.Normalize("ALI.VELI@EXAMPLE.COM") {
		t.Fatal("case variants must normalize equally")
	}
}
