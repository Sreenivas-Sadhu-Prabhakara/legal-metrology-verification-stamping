package metrology

import (
	"fmt"
	"sort"
)

// Level is how close one instrument is to needing reverification. The live
// levels escalate: an instrument crosses ok, then notice, then warn, then
// urgent, then overdue, and never goes back without a new verification. Two
// levels sit outside that ladder — one for an instrument whose due date cannot
// be worked out, and one for an instrument a repair or a move has made due at
// once.
type Level string

const (
	// LevelReverify: the instrument was repaired or reinstalled and must be
	// reverified before it is used again, whatever the interval says. It reads
	// red and blocks.
	LevelReverify Level = "reverify"
	// LevelNoDate: no last-verification date and no certificate due date, so the
	// due date cannot be worked out. It is not safe to call such an instrument in
	// order, so it reads amber and needs action — never green.
	LevelNoDate  Level = "noDate"
	LevelOK      Level = "ok"
	LevelNotice  Level = "notice"
	LevelWarn    Level = "warn"
	LevelUrgent  Level = "urgent"
	LevelOverdue Level = "overdue"
)

// Tiers are the escalating reminder thresholds in days before the due date.
type Tiers struct {
	NoticeDays int `json:"noticeDays"`
	WarnDays   int `json:"warnDays"`
	UrgentDays int `json:"urgentDays"`
}

// DefaultTiers is 90, 30 and 7 days.
func DefaultTiers() Tiers {
	return Tiers{NoticeDays: DefaultNoticeDays, WarnDays: DefaultWarnDays, UrgentDays: DefaultUrgentDays}
}

// Validate rejects a tier set that cannot mean anything.
func (t Tiers) Validate() error {
	for _, n := range []struct {
		label string
		days  int
	}{
		{"first reminder", t.NoticeDays},
		{"second reminder", t.WarnDays},
		{"final reminder", t.UrgentDays},
	} {
		if n.days < 0 {
			return fmt.Errorf("the %s cannot be a negative number of days", n.label)
		}
		if n.days > MaxTierDays {
			return fmt.Errorf("the %s at %d days is further ahead than this tool will look (%d days)", n.label, n.days, MaxTierDays)
		}
	}
	return nil
}

// Normalise sorts the three tiers so the earliest reminder is always the widest.
// An owner who types 7, 30, 90 into the three boxes in reading order meant the
// same as 90, 30, 7, and a board that silently never fired a reminder because of
// it would be the worst kind of bug.
func (t Tiers) Normalise() Tiers {
	days := []int{t.NoticeDays, t.WarnDays, t.UrgentDays}
	for i := range days {
		if days[i] < 0 {
			days[i] = 0
		}
		if days[i] > MaxTierDays {
			days[i] = MaxTierDays
		}
	}
	sort.Sort(sort.Reverse(sort.IntSlice(days)))
	return Tiers{NoticeDays: days[0], WarnDays: days[1], UrgentDays: days[2]}
}

// Days lists the tiers from widest to narrowest, for the interface to print.
func (t Tiers) Days() []int {
	n := t.Normalise()
	return []int{n.NoticeDays, n.WarnDays, n.UrgentDays}
}

// Status is the verdict on one instrument as of one day.
type Status struct {
	Level Level `json:"level"`
	// DaysLeft is whole days from asOf to the due date: zero on the due day
	// itself, negative once it has passed. It is meaningful only when HasDue.
	DaysLeft int    `json:"daysLeft"`
	HasDue   bool   `json:"hasDue"`
	TierDays int    `json:"tierDays"`
	Label    string `json:"label"`
	Colour   string `json:"colour"`
}

// StatusOf is the whole alert rule, and the only place it is written.
//
// A stamp is valid through the whole of its due date — an instrument whose
// certificate runs "to 15 January 2028" is in order on the 15th — so the due day
// itself is nought days left and inside the final reminder tier, not overdue. It
// becomes overdue on the following day. The tiers are inclusive at their
// boundary.
//
// reverifyNow wins over everything: a repaired or reinstalled instrument must be
// reverified before use whatever the interval arithmetic says.
func StatusOf(dueOn Date, asOf Date, reverifyNow bool, tiers Tiers) Status {
	if reverifyNow {
		return Status{
			Level:  LevelReverify,
			HasDue: !dueOn.Zero(),
			Label:  "reverify now — after repair or reinstallation",
			Colour: "red",
		}
	}
	if dueOn.Zero() {
		return Status{
			Level:  LevelNoDate,
			Label:  "no due date — enter the last verification date or the date on the certificate",
			Colour: "amber",
		}
	}

	t := tiers.Normalise()
	left := DaysBetween(asOf, dueOn)
	base := Status{HasDue: true, DaysLeft: left}

	switch {
	case left < 0:
		base.Level = LevelOverdue
		base.Label = fmt.Sprintf("overdue by %s", plural(-left, "day", "days"))
		base.Colour = "red"
	case left <= t.UrgentDays:
		base.Level = LevelUrgent
		base.TierDays = t.UrgentDays
		base.Label = leftLabel(left)
		base.Colour = "red"
	case left <= t.WarnDays:
		base.Level = LevelWarn
		base.TierDays = t.WarnDays
		base.Label = leftLabel(left)
		base.Colour = "amber"
	case left <= t.NoticeDays:
		base.Level = LevelNotice
		base.TierDays = t.NoticeDays
		base.Label = leftLabel(left)
		base.Colour = "amber"
	default:
		base.Level = LevelOK
		base.Label = leftLabel(left)
		base.Colour = "green"
	}
	return base
}

func leftLabel(days int) string {
	if days == 0 {
		return "due today"
	}
	return plural(days, "day", "days") + " left"
}

func plural(n int, one, many string) string {
	if n == 1 {
		return fmt.Sprintf("%d %s", n, one)
	}
	return fmt.Sprintf("%d %s", n, many)
}

// NeedsAction reports whether a status is one the firm has to do something
// about: anything from the first reminder onwards, plus an instrument whose due
// date could not be worked out, plus one awaiting reverification after a repair.
func (s Status) NeedsAction() bool {
	switch s.Level {
	case LevelNotice, LevelWarn, LevelUrgent, LevelOverdue, LevelNoDate, LevelReverify:
		return true
	default:
		return false
	}
}

// rank orders the worklist: the worst thing first, then the soonest due date.
func (s Status) rank() int {
	switch s.Level {
	case LevelReverify:
		return 0
	case LevelOverdue:
		return 1
	case LevelUrgent:
		return 2
	case LevelWarn:
		return 3
	case LevelNoDate:
		return 4
	case LevelNotice:
		return 5
	case LevelOK:
		return 6
	default:
		return 7
	}
}

// Counts summarises a worklist for the strip of figures above it.
type Counts struct {
	Reverify int `json:"reverify"`
	Overdue  int `json:"overdue"`
	Urgent   int `json:"urgent"`
	Warn     int `json:"warn"`
	NoDate   int `json:"noDate"`
	Notice   int `json:"notice"`
	OK       int `json:"ok"`
	Total    int `json:"total"`
}

// Summarise counts the rows by level.
func Summarise(rows []BoardRow) Counts {
	var c Counts
	for _, row := range rows {
		c.Total++
		switch row.Status.Level {
		case LevelReverify:
			c.Reverify++
		case LevelOverdue:
			c.Overdue++
		case LevelUrgent:
			c.Urgent++
		case LevelWarn:
			c.Warn++
		case LevelNoDate:
			c.NoDate++
		case LevelNotice:
			c.Notice++
		case LevelOK:
			c.OK++
		}
	}
	return c
}
