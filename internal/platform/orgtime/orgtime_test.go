package orgtime

import "testing"

func TestLocationDefaultsToIstanbul(t *testing.T) {
	for name, wantOK := range map[string]bool{"": true, "Local": false, "Mars/Olympus": false, "../etc/passwd": false} {
		loc, ok := LocationOrDefault(name)
		if loc.String() != DefaultTimeZone || ok != wantOK {
			t.Errorf("%q: got %s ok=%v, want %s ok=%v", name, loc, ok, DefaultTimeZone, wantOK)
		}
	}
}
