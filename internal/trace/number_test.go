package trace

import "testing"

func TestParseQuantityUnits(t *testing.T) {
	cases := []struct {
		amount, unit string
		wantAmount   int64
		wantBase     string
	}{
		{"300", "g", 300, "g"},
		{"1.5", "kg", 1500, "g"},
		{"2", "kg", 2000, "g"},
		{"2.25", "m", 225, "cm"},
		{"80", "cm", 80, "cm"},
		{"3", "pcs", 3, "pcs"},
		{"300.0", "g", 300, "g"}, // trailing zero past the unit's precision is allowed
		{"", "g", 0, ""},         // empty is "not recorded"
	}
	for _, c := range cases {
		q, err := ParseQuantity(c.amount, c.unit)
		if err != nil {
			t.Fatalf("ParseQuantity(%q,%q): unexpected error %v", c.amount, c.unit, err)
		}
		if q.Amount != c.wantAmount || q.Base != c.wantBase {
			t.Errorf("ParseQuantity(%q,%q) = {%d %q}, want {%d %q}", c.amount, c.unit, q.Amount, q.Base, c.wantAmount, c.wantBase)
		}
	}
}

func TestParseQuantityGrouping(t *testing.T) {
	ok := []struct {
		amount string
		want   int64
	}{
		{"100,000", 100000},    // international grouping
		{"1,000,000", 1000000}, // international, two groups
		{"1,00,000", 100000},   // Indian grouping
		{"10,00,000", 1000000}, // Indian grouping
		{"12,34,567", 1234567}, // Indian grouping, mixed sizes
		{"12345", 12345},       // no grouping at all
	}
	for _, c := range ok {
		q, err := ParseQuantity(c.amount, "g")
		if err != nil {
			t.Fatalf("ParseQuantity(%q): unexpected error %v", c.amount, err)
		}
		if q.Amount != c.want {
			t.Errorf("ParseQuantity(%q) = %d, want %d", c.amount, q.Amount, c.want)
		}
	}

	bad := []string{
		"1,5",     // stray comma / decimal comma
		"80,50",   // decimal comma
		"1,00,00", // misplaced group (last group only two digits)
		"1,2345",  // last group too long
		"1,,000",  // empty group
		"abc",     // not a number
		"1.2.3",   // two decimal points
		"1,000.5,0",
		"-5", // negative
	}
	for _, s := range bad {
		if _, err := ParseQuantity(s, "g"); err == nil {
			t.Errorf("ParseQuantity(%q) accepted a malformed number; want an error", s)
		}
	}
}

func TestParseQuantityDecimalCommaRejected(t *testing.T) {
	// A decimal comma must never be read as a thousands separator.
	if q, err := ParseQuantity("1,5", "kg"); err == nil {
		t.Errorf("ParseQuantity(%q, kg) = %v, want an error (a decimal comma is not grouping)", "1,5", q)
	}
}

func TestParseQuantityTooFine(t *testing.T) {
	// Half a gram cannot be stored in whole grams; refuse rather than round.
	if _, err := ParseQuantity("0.5", "g"); err == nil {
		t.Error("ParseQuantity(0.5, g) was accepted; want a refusal, not silent rounding")
	}
	// But kilograms carry three places, so 0.5 kg = 500 g is fine.
	q, err := ParseQuantity("0.5", "kg")
	if err != nil || q.Amount != 500 {
		t.Errorf("ParseQuantity(0.5, kg) = {%d %q}, %v; want 500 g", q.Amount, q.Base, err)
	}
}

func TestParseQuantityUnknownUnit(t *testing.T) {
	if _, err := ParseQuantity("5", "tonnes"); err == nil {
		t.Error("ParseQuantity accepted an unknown unit; the server must not trust the form")
	}
}

// TestQuantityRoundTrip is the trap the brief names: every value the tool writes
// into an input must read back through the same parser as the same figure.
func TestQuantityRoundTrip(t *testing.T) {
	cases := []struct {
		base int64
		b    string
		unit string
	}{
		{1500, "g", "kg"},
		{1500, "g", "g"},
		{225, "cm", "m"},
		{80, "cm", "cm"},
		{3, "pcs", "pcs"},
		{1000000, "g", "kg"},
		{1, "g", "kg"}, // 0.001 kg
	}
	for _, c := range cases {
		q := Quantity{Amount: c.base, Base: c.b}
		s := FormatForInput(q, c.unit)
		back, err := ParseQuantity(s, c.unit)
		if err != nil {
			t.Fatalf("round trip %d %s via %q unit: parse error %v", c.base, c.b, s, err)
		}
		if back.Amount != c.base || back.Base != c.b {
			t.Errorf("round trip %d %s: FormatForInput=%q parsed back to {%d %q}", c.base, c.b, s, back.Amount, back.Base)
		}
	}
}
