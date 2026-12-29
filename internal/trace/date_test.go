package trace

import "testing"

func TestParseDate(t *testing.T) {
	if _, err := ParseDate("2026-02-30"); err == nil {
		t.Error("ParseDate accepted 2026-02-30, an impossible day")
	}
	if _, err := ParseDate("2027-02-29"); err == nil {
		t.Error("ParseDate accepted 2027-02-29 in a non-leap year")
	}
	d, err := ParseDate("2026-03-01")
	if err != nil || d.Year != 2026 || d.Month != 3 || d.Day != 1 {
		t.Errorf("ParseDate(2026-03-01) = %+v, %v", d, err)
	}
	z, err := ParseDate("")
	if err != nil || !z.Zero() {
		t.Errorf("ParseDate(\"\") = %+v, %v; want the zero date", z, err)
	}
}

func TestDateString(t *testing.T) {
	if got := NewDate(2026, 12, 29).String(); got != "2026-12-29" {
		t.Errorf("String = %q, want 2026-12-29", got)
	}
	if got := (Date{}).String(); got != "" {
		t.Errorf("zero date String = %q, want empty", got)
	}
}
