package infra

import (
	"bytes"
	"strings"
	"testing"
)

func TestTitleKey(t *testing.T) {
	k := TitleKeys{}
	for _, same := range [][]string{
		{"IŞIK Lojistik", "ışık lojistik", "Işık  LOJİSTİK", " işik\tlojistik "},
		{"İZMİR", "izmir", "Izmir", "i\u0307zmi\u0307r", "I\u0307zmir"},
		{"LIMITED", "Limited", "limıted"},
		{"Çağrı A.Ş.", "ÇAĞRI a.ş.", "C\u0327ag\u0306rı A.S\u0327."},
		{"Straße", "STRASSE"},
		{"Aras", "Aras\u200b", "\ufeffAras", "Ar\u200das", "Aras\u200e", "Ar\u00adas", "Aras \u3164", "Aras\u2800"},
	} {
		for _, s := range same[1:] {
			if !bytes.Equal(k.Key(same[0]), k.Key(s)) {
				t.Errorf("%q and %q are one title: %q, %q", same[0], s, fold(same[0]), fold(s))
			}
		}
	}
	for _, pair := range [][2]string{{"Aras", "Aras Kargo"}, {"Işık", "Isık"}, {"Oz", "Öz"}, {"A B", "AB"}} {
		if bytes.Equal(k.Key(pair[0]), k.Key(pair[1])) {
			t.Errorf("%q and %q are two titles", pair[0], pair[1])
		}
	}
	// 200 characters that NFKC makes eighteen times longer
	if long := strings.Repeat("ﷺ", 200); len(fold(long)) < 2000 || len(k.Key(long)) != 32 {
		t.Errorf("the key has a fixed size: %d for %d bytes", len(k.Key(long)), len(fold(long)))
	}
}
