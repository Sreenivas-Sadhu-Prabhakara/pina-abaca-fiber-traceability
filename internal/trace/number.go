package trace

import (
	"fmt"
	"strings"
)

// Quantity is an amount of material in exact integer minor units of its base.
// Mass is counted in whole grams, length in whole centimetres, and a count in
// whole pieces. There is no binary float anywhere near a quantity: a value
// typed as kilograms or metres is converted to the base integer at the door and
// stored as that integer, so two quantities only ever compare as integers.
//
// Base is the empty string for "not recorded", which is different from a
// recorded zero and is treated as unknown by the reconciliation.
type Quantity struct {
	Amount int64  `json:"amount"`
	Base   string `json:"base"`
}

// Recorded reports whether a quantity was actually entered.
func (q Quantity) Recorded() bool { return q.Base != "" }

// unitSpec maps an input unit the form offers to the base integer it is stored
// in and the number of decimal places that conversion carries. A kilogram is
// three decimal places of a gram; a metre is two of a centimetre.
type unitSpec struct {
	base     string
	decimals int
}

var units = map[string]unitSpec{
	"g":   {"g", 0},
	"kg":  {"g", 3},
	"cm":  {"cm", 0},
	"m":   {"cm", 2},
	"pcs": {"pcs", 0},
}

// InputUnits are the units the form may send, listed so the server can reject
// anything else rather than trust the form.
var InputUnits = []string{"g", "kg", "cm", "m", "pcs"}

// maxQtyBase caps a quantity at ten million base units — ten tonnes of fibre or
// a hundred kilometres of cloth — so a mistyped figure cannot overflow or
// dominate a sheet. A pina or abaca batch is grams and metres, never this.
const maxQtyBase = 10_000_000

// BaseLabel is the word shown beside a base amount.
func BaseLabel(base string) string {
	switch base {
	case "g":
		return "g"
	case "cm":
		return "cm"
	case "pcs":
		return "pcs"
	}
	return ""
}

// Display renders a quantity in its base unit, plainly and without a thousands
// separator, so what is shown reads back through ParseQuantity unchanged.
func (q Quantity) Display() string {
	if !q.Recorded() {
		return "not recorded"
	}
	return fmt.Sprintf("%d %s", q.Amount, BaseLabel(q.Base))
}

// ParseQuantity reads an amount typed in one of the input units and returns the
// exact base-integer quantity. An empty amount is "not recorded" and is allowed.
// A malformed number is refused with a message that quotes what was typed, so a
// comma the tool will not accept never becomes a silently different figure.
func ParseQuantity(amount, unit string) (Quantity, error) {
	amount = strings.TrimSpace(amount)
	unit = strings.TrimSpace(strings.ToLower(unit))
	if amount == "" {
		return Quantity{}, nil
	}
	spec, ok := units[unit]
	if !ok {
		return Quantity{}, fmt.Errorf("%q is not a unit this tool records (use g, kg, cm, m or pcs)", unit)
	}
	scaled, err := parseGroupedDecimal(amount, spec.decimals)
	if err != nil {
		return Quantity{}, err
	}
	if scaled > maxQtyBase {
		return Quantity{}, fmt.Errorf("%q is larger than this tool records for one hop", amount)
	}
	return Quantity{Amount: scaled, Base: spec.base}, nil
}

// FormatForInput renders a stored base quantity back into a plain decimal string
// in the given input unit, for pre-filling an edit form. It is the exact inverse
// of ParseQuantity, so a figure the tool writes into an input reads back as the
// same base integer. It never emits a thousands separator.
func FormatForInput(q Quantity, unit string) string {
	if !q.Recorded() {
		return ""
	}
	spec, ok := units[unit]
	if !ok || spec.base != q.Base {
		// Asked for a unit of the wrong dimension; show the base amount so the
		// value is never silently mangled.
		return fmt.Sprintf("%d", q.Amount)
	}
	if spec.decimals == 0 {
		return fmt.Sprintf("%d", q.Amount)
	}
	div := pow10(spec.decimals)
	whole := q.Amount / div
	frac := q.Amount % div
	if frac == 0 {
		return fmt.Sprintf("%d", whole)
	}
	fracStr := fmt.Sprintf("%0*d", spec.decimals, frac)
	fracStr = strings.TrimRight(fracStr, "0")
	return fmt.Sprintf("%d.%s", whole, fracStr)
}

func pow10(n int) int64 {
	v := int64(1)
	for i := 0; i < n; i++ {
		v *= 10
	}
	return v
}

// parseGroupedDecimal reads a non-negative decimal with an optional, well-formed
// thousands grouping and returns it scaled to maxFrac decimal places as an
// integer. It accepts international grouping (1,000,000) and Indian grouping
// (10,00,000), and refuses a decimal comma (80,50), a stray comma (1,5) and a
// misplaced group (1,00,00) rather than guessing. A '.' is the only decimal
// mark.
func parseGroupedDecimal(s string, maxFrac int) (int64, error) {
	raw := s
	if strings.ContainsAny(s, " \t") {
		return 0, fmt.Errorf("%q has a space in the middle of a number", raw)
	}
	if strings.Contains(s, "-") {
		return 0, fmt.Errorf("%q is negative; a quantity cannot be", raw)
	}
	intPart, fracPart := s, ""
	if i := strings.IndexByte(s, '.'); i >= 0 {
		intPart, fracPart = s[:i], s[i+1:]
		if strings.ContainsRune(fracPart, '.') {
			return 0, fmt.Errorf("%q has more than one decimal point", raw)
		}
		if strings.ContainsRune(fracPart, ',') {
			return 0, fmt.Errorf("%q puts a comma after the decimal point", raw)
		}
	}
	if intPart == "" {
		intPart = "0"
	}

	digits, err := ungroup(intPart, raw)
	if err != nil {
		return 0, err
	}
	for _, r := range fracPart {
		if r < '0' || r > '9' {
			return 0, fmt.Errorf("%q is not a plain number", raw)
		}
	}
	// Digits past what this unit stores are allowed only if they are zeros, so
	// "300.0" grams is fine but "0.5" grams (half a gram we cannot store) is
	// refused rather than rounded away.
	if len(fracPart) > maxFrac {
		for _, r := range fracPart[maxFrac:] {
			if r != '0' {
				return 0, fmt.Errorf("%q is finer than this unit records", raw)
			}
		}
		fracPart = fracPart[:maxFrac]
	}
	for len(fracPart) < maxFrac {
		fracPart += "0"
	}

	combined := digits + fracPart
	if combined == "" {
		return 0, fmt.Errorf("%q is not a number", raw)
	}
	var val int64
	for _, r := range combined {
		val = val*10 + int64(r-'0')
		if val > maxQtyBase*pow10(maxFrac)+pow10(maxFrac) {
			return 0, fmt.Errorf("%q is larger than this tool records for one hop", raw)
		}
	}
	return val, nil
}

// ungroup strips a valid thousands grouping from an integer string and returns
// the bare digits, or an error naming what was typed if the grouping is not
// well formed.
func ungroup(intPart, raw string) (string, error) {
	if intPart == "" {
		return "", fmt.Errorf("%q is not a number", raw)
	}
	if !strings.Contains(intPart, ",") {
		for _, r := range intPart {
			if r < '0' || r > '9' {
				return "", fmt.Errorf("%q is not a plain number", raw)
			}
		}
		return intPart, nil
	}
	segs := strings.Split(intPart, ",")
	for _, seg := range segs {
		if seg == "" {
			return "", fmt.Errorf("%q has a misplaced comma", raw)
		}
		for _, r := range seg {
			if r < '0' || r > '9' {
				return "", fmt.Errorf("%q is not a plain number", raw)
			}
		}
	}
	last := segs[len(segs)-1]
	if len(last) != 3 {
		return "", fmt.Errorf("%q is not a number with thousands grouping (its last group is not three digits)", raw)
	}
	if !groupsOK(segs, 3) && !groupsOK(segs, 2) {
		return "", fmt.Errorf("%q is not a number with thousands grouping", raw)
	}
	return strings.Join(segs, ""), nil
}

// groupsOK checks a grouping where the first segment is 1..mid digits, every
// middle segment is exactly mid digits, and the last is 3. mid is 3 for
// international grouping and 2 for Indian.
func groupsOK(segs []string, mid int) bool {
	if len(segs) < 2 {
		return false
	}
	if len(segs[0]) < 1 || len(segs[0]) > mid {
		return false
	}
	for _, seg := range segs[1 : len(segs)-1] {
		if len(seg) != mid {
			return false
		}
	}
	return len(segs[len(segs)-1]) == 3
}
