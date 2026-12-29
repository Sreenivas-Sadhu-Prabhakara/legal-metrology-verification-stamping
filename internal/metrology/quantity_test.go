package metrology

import "testing"

// Trap 25 / honesty-risk 6: a typed capacity with a comma must never be silently
// mangled. "50,000" is fifty thousand, not fifty; "1,5" is not fifteen. A wrong
// capacity is a wrong reconciliation against the stamp.
func TestParseQuantityGrouping(t *testing.T) {
	ok := []struct {
		in   string
		want string
	}{
		{"50000", "50000"},
		{"50,000", "50000"},      // international grouping
		{"50,00,000", "5000000"}, // Indian grouping
		{"1,00,000", "100000"},   // Indian
		{"100,000", "100000"},    // international
		{"500", "500"},
		{"0.5", "0.5"},
		{"50000.250", "50000.250"},
		{"1,000.5", "1000.5"},
		{"007", "7"}, // leading zeros stripped
		{"0", "0"},
	}
	for _, c := range ok {
		q, err := ParseQuantity(c.in, "kg")
		if err != nil {
			t.Errorf("ParseQuantity(%q) errored: %v", c.in, err)
			continue
		}
		if q.Value != c.want {
			t.Errorf("ParseQuantity(%q) = %q, want %q", c.in, q.Value, c.want)
		}
	}

	bad := []string{
		"1,5",      // decimal comma
		"80,50",    // stray two-digit group read as a price
		"1,00,00",  // misplaced group (last not three digits)
		"50,0000",  // four-digit group
		"5,00,00",  // Indian with bad last group
		",500",     // leading comma
		"500,",     // trailing comma
		"1,,000",   // empty group
		"1.2.3",    // two dots
		"50 000",   // space
		"abc",      // not a number
		".5",       // no integer digit
		"5.",       // dot with no fraction
		"-5",       // negative
		"12,34,56", // neither grouping consistent
	}
	for _, in := range bad {
		if _, err := ParseQuantity(in, "kg"); err == nil {
			t.Errorf("ParseQuantity(%q) was accepted; it should be refused", in)
		}
	}
}

// Round-trip: every value the tool writes back into a form must read through the
// same parser unchanged (brief trap 25, second half).
func TestParseQuantityRoundTrip(t *testing.T) {
	for _, in := range []string{"50000", "50,000", "1,00,000", "0.5", "123456.75"} {
		q, err := ParseQuantity(in, "t")
		if err != nil {
			t.Fatalf("ParseQuantity(%q): %v", in, err)
		}
		again, err := ParseQuantity(q.Value, q.Unit)
		if err != nil {
			t.Fatalf("re-parsing stored %q failed: %v", q.Value, err)
		}
		if again != q {
			t.Errorf("round trip of %q changed %+v -> %+v", in, q, again)
		}
	}
}

func TestParseQuantityUnit(t *testing.T) {
	if _, err := ParseQuantity("50", "furlongs"); err == nil {
		t.Error("an unknown unit should be refused (trap 12)")
	}
	if _, err := ParseQuantity("50", ""); err == nil {
		t.Error("a value with no unit should be refused")
	}
	if _, err := ParseQuantity("", "kg"); err == nil {
		t.Error("a unit with no value should be refused")
	}
	q, err := ParseQuantity("", "")
	if err != nil || !q.Zero() {
		t.Errorf("empty capacity should parse to zero quantity, got %+v err %v", q, err)
	}
}
