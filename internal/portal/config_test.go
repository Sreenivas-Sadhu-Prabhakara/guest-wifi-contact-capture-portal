package portal

import "testing"

func TestConfigValidate(t *testing.T) {
	c := DefaultConfig()
	if err := c.Validate(); err == nil {
		t.Fatal("a config with no business name should be refused")
	}
	c.BusinessName = "Seaview"
	if err := c.Validate(); err != nil {
		t.Fatalf("a named config should validate: %v", err)
	}

	bad := c
	bad.AskEmail, bad.AskPhone = false, false
	if err := bad.Validate(); err == nil {
		t.Fatal("a config that asks for neither email nor phone should be refused")
	}

	bad = c
	bad.ReviewURL = "javascript:alert(1)"
	if err := bad.Validate(); err == nil {
		t.Fatal("a non-http review link should be refused")
	}

	ok := c
	ok.ReviewURL = "https://g.page/r/abc/review"
	if err := ok.Validate(); err != nil {
		t.Fatalf("a valid https review link should pass: %v", err)
	}
}

func TestParseRegionRejectsLabelText(t *testing.T) {
	// trap 12: an <option> that submits its own label must be caught here.
	if _, err := ParseRegion("— choose —"); err == nil {
		t.Fatal("a placeholder label was accepted as a region")
	}
	if r, err := ParseRegion("ph"); err != nil || r != Philippines {
		t.Fatalf("ph should parse: %v %q", err, r)
	}
}

func TestBasisByRegion(t *testing.T) {
	in := DefaultConfig()
	if id, sourced := in.EnquiryBasis(); id != "trai" || !sourced {
		t.Fatalf("India enquiry basis wrong: %q %v", id, sourced)
	}
	ph := DefaultConfig()
	ph.Region = Philippines
	if _, sourced := ph.RetentionBasis(); sourced {
		t.Fatal("PH retention has no sourced figure; must not read as sourced")
	}
}
