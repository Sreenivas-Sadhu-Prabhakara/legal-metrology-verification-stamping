package metrology

import (
	"fmt"
	"strings"
)

// Quantity is an instrument's capacity — "50000 kg", "500 g", "10 kL" — held as
// an EXACT decimal and a unit. The value never becomes a binary float: it is a
// string of digits with at most one decimal point, so a 50 t weighbridge and a
// 1 mg standard weight both round-trip without the drift a float would add. The
// capacity is a quantity a Legal Metrology officer reconciles against the stamp,
// which is why it gets exact treatment even though this tool does no arithmetic
// on it.
type Quantity struct {
	// Value is the canonical plain-decimal string, with no thousands grouping:
	// "50000", "0.5", or "" when nothing was recorded.
	Value string `json:"value"`
	// Unit is one of the units in Units(), or "" when nothing was recorded.
	Unit string `json:"unit"`
}

// Zero reports a capacity that was never recorded.
func (q Quantity) Zero() bool { return q.Value == "" && q.Unit == "" }

// String renders the capacity for a label, value then unit. The value is plain
// (ungrouped) so it reads back through ParseQuantity unchanged.
func (q Quantity) String() string {
	switch {
	case q.Value == "" && q.Unit == "":
		return ""
	case q.Unit == "":
		return q.Value
	case q.Value == "":
		return q.Unit
	default:
		return q.Value + " " + q.Unit
	}
}

// Units lists the measuring units this tool accepts, grouped by what they
// measure, in the order the interface offers them. Legal Metrology instruments
// are weighed, measured by volume, measured by length or counted, so the list
// covers all four.
func Units() []string {
	return []string{"mg", "g", "kg", "t", "mL", "L", "kL", "mm", "cm", "m", "nos"}
}

// ParseUnit validates a unit against the known list. An empty unit is allowed
// (nothing recorded); an unknown one is refused rather than trusted, because it
// could be a mistyped <option> value (brief trap 12).
func ParseUnit(raw string) (string, error) {
	u := strings.TrimSpace(raw)
	if u == "" {
		return "", nil
	}
	for _, known := range Units() {
		if u == known {
			return u, nil
		}
	}
	return "", fmt.Errorf("%q is not a unit this tool knows: use one of %s", raw, strings.Join(Units(), ", "))
}

// ParseQuantity reads a capacity typed by a person, with a unit chosen from a
// list. Both may be empty (nothing recorded). A value needs a unit, so the
// board never shows a bare "50000" that could be kilograms or litres.
//
// Commas are accepted ONLY as a well-formed thousands separator, Indian
// (1,00,000) or international (100,000). A decimal comma (1,5), a misplaced
// group (1,00,00) and a stray group (80,50 read as a price) are all refused with
// the text that was typed, because silently turning 50,000 into 50 is how this
// class of tool has shorted a reconciliation before (brief trap 25).
func ParseQuantity(rawValue, rawUnit string) (Quantity, error) {
	unit, err := ParseUnit(rawUnit)
	if err != nil {
		return Quantity{}, err
	}
	value := strings.TrimSpace(rawValue)
	if value == "" {
		if unit != "" {
			return Quantity{}, fmt.Errorf("a capacity needs a number as well as a unit (%s)", unit)
		}
		return Quantity{}, nil
	}
	canon, err := parseDecimal(value)
	if err != nil {
		return Quantity{}, err
	}
	if unit == "" {
		return Quantity{}, fmt.Errorf("a capacity of %s needs a unit: pick one of %s", canon, strings.Join(Units(), ", "))
	}
	return Quantity{Value: canon, Unit: unit}, nil
}

// maxIntDigits and maxFracDigits bound a capacity so a slipped key cannot bloat
// the data file or print nonsense. A 100,000 t weighbridge is nine integer
// digits in grams; twelve is already far beyond anything real.
const (
	maxIntDigits  = 12
	maxFracDigits = 6
)

// parseDecimal turns a typed number into a canonical plain decimal with no
// grouping. It is the whole of the comma rule and the only place it is written.
func parseDecimal(raw string) (string, error) {
	bad := func() (string, error) {
		return "", fmt.Errorf("%q is not a number this tool can read: use a dot for the decimal (e.g. 1.5) and commas only to group thousands (50,000 or 50,00,000)", raw)
	}
	if strings.Count(raw, ".") > 1 {
		return bad()
	}
	intPart, fracPart, hasFrac := raw, "", false
	if i := strings.IndexByte(raw, '.'); i >= 0 {
		intPart, fracPart, hasFrac = raw[:i], raw[i+1:], true
	}

	intDigits, err := ungroup(intPart)
	if err != nil {
		return bad()
	}
	if intDigits == "" {
		return bad()
	}
	if hasFrac {
		if fracPart == "" || !allDigits(fracPart) {
			return bad()
		}
		if len(fracPart) > maxFracDigits {
			return "", fmt.Errorf("%q has more decimal places than this tool keeps (%d)", raw, maxFracDigits)
		}
	}

	intDigits = stripLeadingZeros(intDigits)
	if len(intDigits) > maxIntDigits {
		return "", fmt.Errorf("%q is a larger capacity than this tool takes (%d digits)", raw, maxIntDigits)
	}
	if !hasFrac {
		return intDigits, nil
	}
	return intDigits + "." + fracPart, nil
}

// ungroup validates the integer part's thousands grouping and returns it with
// the commas removed. No comma at all is fine. Commas must form either an Indian
// group (a final group of three digits, every group to its left exactly two,
// the leftmost one or two) or an international group (a final group of three,
// every group to its left exactly three, the leftmost one to three).
func ungroup(intPart string) (string, error) {
	if intPart == "" {
		return "", fmt.Errorf("empty")
	}
	if !strings.Contains(intPart, ",") {
		if !allDigits(intPart) {
			return "", fmt.Errorf("not digits")
		}
		return intPart, nil
	}
	groups := strings.Split(intPart, ",")
	for _, g := range groups {
		if g == "" || !allDigits(g) {
			return "", fmt.Errorf("empty or non-digit group")
		}
	}
	last := len(groups) - 1
	if len(groups[last]) != 3 {
		return "", fmt.Errorf("final group is not three digits")
	}
	intlOK, indianOK := true, true
	for i := 0; i < last; i++ {
		g := groups[i]
		if i == 0 {
			if len(g) < 1 || len(g) > 3 {
				intlOK = false
			}
			if len(g) < 1 || len(g) > 2 {
				indianOK = false
			}
			continue
		}
		if len(g) != 3 {
			intlOK = false
		}
		if len(g) != 2 {
			indianOK = false
		}
	}
	if !intlOK && !indianOK {
		return "", fmt.Errorf("grouping is neither Indian nor international")
	}
	return strings.Join(groups, ""), nil
}

func allDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func stripLeadingZeros(s string) string {
	i := 0
	for i < len(s)-1 && s[i] == '0' {
		i++
	}
	return s[i:]
}
