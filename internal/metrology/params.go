package metrology

// Every tunable figure lives here, is labelled a default, and can be changed
// inside the tool. The reverification intervals themselves live in types.go,
// each carrying its own source; this file holds the reminder lead times and the
// sanity caps.

// The default escalating reminder tiers, in days before the due date. Ninety
// days is about when a firm can still book an officer's or test centre's visit
// calmly; thirty is the last comfortable moment; seven is an emergency. These
// are this tool's own convention, not a statutory requirement — the owner sets
// their own.
const (
	DefaultNoticeDays = 90
	DefaultWarnDays   = 30
	DefaultUrgentDays = 7
)

// MaxTierDays caps a tier so a mistyped figure cannot swallow the whole board.
const MaxTierDays = 3650

const (
	// MaxIntervalMonths caps a reverification interval at ten years, longer than
	// anything rule 27(2) sets and short enough that a typo is caught.
	MaxIntervalMonths = 120
	// MaxTextLen caps every free-text field the owner types.
	MaxTextLen = 500
	// MaxInstruments caps the register. A service firm tracks hundreds, not tens
	// of thousands; the cap stops a broken import filling the disk.
	MaxInstruments = 5000
	// earliestYear and latestYear bound a typed date, so a slipped digit shows
	// up as an error rather than a verification recorded in the year 226.
	earliestYear = 1990
	latestYear   = 2200
)
