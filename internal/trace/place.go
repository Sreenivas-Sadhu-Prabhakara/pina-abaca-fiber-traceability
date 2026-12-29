package trace

import "strings"

// Place is where a hop happened. The InPhilippines flag is the fact RA 9242
// turns on, kept as its own boolean rather than inferred from the text, because
// a province name the tool does not recognise must not quietly decide a legal
// question. The maker asserts it.
type Place struct {
	Barangay      string `json:"barangay"`
	Municipality  string `json:"municipality"`
	Province      string `json:"province"`
	InPhilippines bool   `json:"inPhilippines"`
}

// Recorded reports whether any part of the place was given.
func (p Place) Recorded() bool {
	return strings.TrimSpace(p.Barangay) != "" ||
		strings.TrimSpace(p.Municipality) != "" ||
		strings.TrimSpace(p.Province) != ""
}

// Text renders the place as one line, coarsest part last, for display and the
// provenance sheet.
func (p Place) Text() string {
	parts := make([]string, 0, 3)
	for _, s := range []string{p.Barangay, p.Municipality, p.Province} {
		if t := strings.TrimSpace(s); t != "" {
			parts = append(parts, t)
		}
	}
	if len(parts) == 0 {
		return ""
	}
	return strings.Join(parts, ", ")
}

// foldKey reduces a name to a comparison key with case, spaces and punctuation
// removed, so "Kalibo, Aklan" and "kalibo  aklan" fold to one key and are not
// silently treated as two different origins. It is used only to DETECT
// look-alikes and group the display; the maker's own text is always what is
// shown.
func foldKey(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}
