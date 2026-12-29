package portal

import "testing"

func TestNormaliseEmail(t *testing.T) {
	cases := map[string]string{
		"  Asha@X.com ": "asha@x.com",
		"a@x.com":       "a@x.com",
		"":              "",
	}
	for in, want := range cases {
		if got := NormaliseEmail(in); got != want {
			t.Errorf("NormaliseEmail(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestNormalisePhone(t *testing.T) {
	cases := map[string]string{
		"+91 98765 43210": "+919876543210",
		"98765-43210":     "9876543210",
		"(0917) 555 1234": "09175551234",
		"+":               "",
		"  ":              "",
		"1,5":             "15", // a phone field strips punctuation; see note below
	}
	for in, want := range cases {
		if got := NormalisePhone(in); got != want {
			t.Errorf("NormalisePhone(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestContactKeyPrefersEmailThenPhone(t *testing.T) {
	if k, ok := ContactKey("A@x.com", "999"); !ok || k != "e:a@x.com" {
		t.Fatalf("email should win: %q %v", k, ok)
	}
	if k, ok := ContactKey("", " 99 9 "); !ok || k != "p:999" {
		t.Fatalf("phone fallback wrong: %q %v", k, ok)
	}
	if _, ok := ContactKey("", ""); ok {
		t.Fatal("no contact at all should give no key")
	}
}

func TestLooksLike(t *testing.T) {
	if !looksLike("p:9876543210", "p:+919876543210") {
		t.Fatal("a bare number and its +91 twin should be look-alikes")
	}
	if looksLike("p:9876543210", "p:9876543210") {
		t.Fatal("identical keys are the same contact, not look-alikes")
	}
	if looksLike("e:a@x.com", "p:9876543210") {
		t.Fatal("an email and a phone are never look-alikes")
	}
	if looksLike("p:1234", "p:5678") {
		t.Fatal("unrelated numbers are not look-alikes")
	}
}
