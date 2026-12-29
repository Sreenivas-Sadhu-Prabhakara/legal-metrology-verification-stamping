package metrology

import (
	"fmt"
	"strings"
	"unicode"
)

// TypeCode identifies a kind of weighing or measuring instrument. The shipped
// codes below are the ones the tool carries a default reverification interval
// for; the owner may add any other slug, because no list of instrument types is
// ever complete and a tracker that refuses to hold one is useless.
type TypeCode string

// The shipped instrument types.
const (
	TypeWeight          TypeCode = "weight"
	TypeCapacityMeasure TypeCode = "capacity-measure"
	TypeLengthMeasure   TypeCode = "length-measure"
	TypeMeasuringTape   TypeCode = "measuring-tape"
	TypeBeamScale       TypeCode = "beam-scale"
	TypeCounterMachine  TypeCode = "counter-machine"
	TypePetrolDispenser TypeCode = "petrol-dispenser"
	TypeDieselDispenser TypeCode = "diesel-dispenser"
	TypeStorageTank     TypeCode = "storage-tank"
	TypeTankLorry       TypeCode = "tank-lorry"
	TypeWeighbridge     TypeCode = "weighbridge"
	TypeElectronicScale TypeCode = "electronic-scale"
	TypeOther           TypeCode = "other-instrument"
)

// ParseTypeCode validates an instrument-type slug. It is permissive about which
// slugs exist and strict about their shape, because a slug ends up in a CSV
// column, a URL query and a JSON key.
func ParseTypeCode(raw string) (TypeCode, error) {
	slug := strings.ToLower(strings.TrimSpace(raw))
	if slug == "" {
		return "", fmt.Errorf("which instrument type? use a short code such as %q", TypeWeighbridge)
	}
	if len(slug) > 60 {
		return "", fmt.Errorf("the instrument-type code %q is too long: keep it under 60 characters", raw)
	}
	for _, r := range slug {
		if r == '-' || unicode.IsDigit(r) || (r >= 'a' && r <= 'z') {
			continue
		}
		return "", fmt.Errorf("the instrument-type code %q may only use a-z, 0-9 and hyphens", raw)
	}
	return TypeCode(slug), nil
}

// IntervalBasis says where a reverification interval came from, so the interface
// can show the difference between a period a named rule fixes and a period this
// tool has had to read into a residual clause. The distinction is the whole
// point: a weighbridge's interval is NOT named in the amended rule, and a tool
// that showed its own reading as settled law would be the dangerous kind of
// wrong.
type IntervalBasis string

const (
	// BasisSettled: a named rule fixes this interval and the citation is carried
	// with it.
	BasisSettled IntervalBasis = "settled"
	// BasisUnsettled: the instrument is not named in the amended rule, so this is
	// this tool's reading of the residual clause — confirm it with the office.
	BasisUnsettled IntervalBasis = "unsettled"
	// BasisOwner: the owner set the interval themselves.
	BasisOwner IntervalBasis = "owner"
)

// Label is how a basis is written in the interface.
func (b IntervalBasis) Label() string {
	switch b {
	case BasisSettled:
		return "set by the rule"
	case BasisUnsettled:
		return "this tool's reading — confirm"
	case BasisOwner:
		return "you set this"
	default:
		return string(b)
	}
}

// InstrumentType is one shipped instrument type: its default reverification
// interval, where that interval comes from, and the source behind it. Every
// interval is editable per instrument and in the settings; these are starting
// points so an empty register is not useless, never a table the owner must
// accept.
type InstrumentType struct {
	Code          TypeCode      `json:"code"`
	Label         string        `json:"label"`
	Months        int           `json:"months"`
	Basis         IntervalBasis `json:"basis"`
	Note          string        `json:"note"`
	Source        string        `json:"source"`
	SourceURL     string        `json:"sourceUrl"`
	EffectiveDate string        `json:"effectiveDate"`
}

// the citation shared by every interval that the Seventh Amendment fixes.
const (
	srcRule    = "Legal Metrology (General) Rules 2011, rule 27(2), as amended by G.S.R. 905(E) dated 18 December 2025 (Seventh Amendment)"
	srcRuleURL = "https://ssrana.in/articles/verification-of-weights-measures-legal-metrology-act/"
	effDate    = "2025-12-18"
)

// InstrumentTypes is the shipped interval table, in the order the interface
// offers it. The 24-month and 60-month entries are named in the amended rule;
// the weighbridge and the electronic scale are NOT named, so they are carried at
// the residual 12 months but marked unsettled — the one reading in this table
// that the owner must confirm or override with the date on the certificate.
func InstrumentTypes() []InstrumentType {
	twentyFour := func(code TypeCode, label, note string) InstrumentType {
		return InstrumentType{Code: code, Label: label, Months: 24, Basis: BasisSettled, Note: note, Source: srcRule, SourceURL: srcRuleURL, EffectiveDate: effDate}
	}
	return []InstrumentType{
		twentyFour(TypeWeight, "Standard weight", "Weights are reverified every 24 months under the amended rule 27(2)."),
		twentyFour(TypeCapacityMeasure, "Capacity measure", "Capacity measures are reverified every 24 months under the amended rule 27(2)."),
		twentyFour(TypeLengthMeasure, "Length measure", "Length measures are reverified every 24 months under the amended rule 27(2)."),
		twentyFour(TypeMeasuringTape, "Measuring tape", "Tapes are reverified every 24 months under the amended rule 27(2)."),
		twentyFour(TypeBeamScale, "Beam scale", "Beam scales are reverified every 24 months under the amended rule 27(2)."),
		twentyFour(TypeCounterMachine, "Counter machine", "Counter machines are reverified every 24 months under the amended rule 27(2)."),
		twentyFour(TypePetrolDispenser, "Petrol dispenser", "Petrol dispensers were moved to the 24-month list by the Seventh Amendment (18 December 2025); before it they were yearly. Confirm your office is applying the new period."),
		twentyFour(TypeDieselDispenser, "Diesel dispenser", "Diesel dispensers were moved to the 24-month list by the Seventh Amendment (18 December 2025); before it they were yearly. Confirm your office is applying the new period."),
		{Code: TypeStorageTank, Label: "Storage tank", Months: 60, Basis: BasisSettled, Note: "Storage tanks are reverified every 60 months under the amended rule 27(2).", Source: srcRule, SourceURL: srcRuleURL, EffectiveDate: effDate},
		{Code: TypeTankLorry, Label: "Tank lorry", Months: 12, Basis: BasisSettled, Note: "Tank lorries fall under the residual 12-month period in rule 27(2).", Source: srcRule, SourceURL: srcRuleURL, EffectiveDate: effDate},
		{Code: TypeWeighbridge, Label: "Weighbridge", Months: 12, Basis: BasisUnsettled, Note: "Weighbridges are NOT named in the 24-month list of the amended rule, so this tool reads them under the residual 12-month clause. This is not settled — confirm the period with your State Legal Metrology office, or enter the next-verification date printed on the certificate, which always wins.", Source: srcRule, SourceURL: srcRuleURL, EffectiveDate: effDate},
		{Code: TypeElectronicScale, Label: "Electronic weighing scale", Months: 12, Basis: BasisUnsettled, Note: "Electronic scales are NOT named in the 24-month list of the amended rule, so this tool reads them under the residual 12-month clause. This is not settled — confirm with your State Legal Metrology office, or enter the date on the certificate.", Source: srcRule, SourceURL: srcRuleURL, EffectiveDate: effDate},
		{Code: TypeOther, Label: "Other instrument", Months: 12, Basis: BasisUnsettled, Note: "A catch-all for an instrument not in this list. The 12 months is a placeholder — set the interval your office applies, or enter the date on the certificate.", Source: srcRule, SourceURL: srcRuleURL, EffectiveDate: effDate},
	}
}

// TypeByCode returns the shipped type for a code, and whether there is one.
func TypeByCode(code TypeCode) (InstrumentType, bool) {
	for _, t := range InstrumentTypes() {
		if t.Code == code {
			return t, true
		}
	}
	return InstrumentType{}, false
}

// VerifierKind is who carried out the verification and stamping. Since the
// Government Approved Test Centre amendments, this can be a State officer or an
// approved test centre, so the register records which.
type VerifierKind string

const (
	VerifierNone    VerifierKind = ""
	VerifierOfficer VerifierKind = "state-officer"
	VerifierGATC    VerifierKind = "gatc"
)

// Label is how a verifier kind is written in the interface.
func (v VerifierKind) Label() string {
	switch v {
	case VerifierOfficer:
		return "State Legal Metrology officer"
	case VerifierGATC:
		return "Government Approved Test Centre"
	default:
		return "not recorded"
	}
}

// ParseVerifierKind reads a verifier kind, treating an empty one as not
// recorded and refusing anything else rather than trusting a stray value.
func ParseVerifierKind(raw string) (VerifierKind, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "":
		return VerifierNone, nil
	case string(VerifierOfficer), "officer", "state":
		return VerifierOfficer, nil
	case string(VerifierGATC), "test-centre", "test-center":
		return VerifierGATC, nil
	default:
		return "", fmt.Errorf("%q is not a verifier this tool knows: use state-officer or gatc", raw)
	}
}

// normKey folds a free-text name for matching, so "ABC Traders", "abc  traders"
// and "A.B.C. Traders" are recognised as one client and the per-client rollup
// does not split one customer's instruments across two look-alike rows (brief
// trap 20). Case, spaces and punctuation are all removed.
func normKey(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}
