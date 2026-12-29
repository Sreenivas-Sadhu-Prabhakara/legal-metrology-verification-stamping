package metrology

import (
	"fmt"
	"sort"
	"strings"
	"unicode"
)

// Instrument is one row of the register: one weighing or measuring instrument,
// belonging to one client of the service firm, with the date it was last
// verified and stamped.
//
// There is no document vault here and there never will be. DocRef holds a path
// or a note in the firm's own words to where the stamping certificate is kept;
// the tool neither reads it, copies it, nor uploads it.
type Instrument struct {
	ID string `json:"id"`

	Client        string   `json:"client"`
	Type          TypeCode `json:"type"`
	Make          string   `json:"make"`
	Serial        string   `json:"serial"`
	Capacity      Quantity `json:"capacity"`
	AccuracyClass string   `json:"accuracyClass"`
	State         string   `json:"state"`
	Location      string   `json:"location"`

	LastVerifiedOn Date         `json:"lastVerifiedOn"`
	CertNumber     string       `json:"certNumber"`
	Verifier       VerifierKind `json:"verifier"`
	VerifierName   string       `json:"verifierName"`

	// IntervalMonths overrides the type's default interval. Zero means "use the
	// default for this type".
	IntervalMonths int `json:"intervalMonths"`
	// DueOverride is the next-verification date printed on the certificate. It
	// wins over the derived due date, and it is what clears the "provisional"
	// mark on a type whose interval this tool is not sure of.
	DueOverride Date `json:"dueOverride"`

	// ReverifyNow records that the instrument was repaired or reinstalled and
	// must be reverified before it is used again, whatever the interval says —
	// rule 27(2) requires reverification after repair or reinstallation.
	ReverifyNow    bool   `json:"reverifyNow"`
	ReverifyReason string `json:"reverifyReason"`

	DocRef string `json:"docRef"`
	Notes  string `json:"notes"`
}

// Business is the service firm the register belongs to. It is only ever shown
// back to the firm; nothing about it leaves the machine.
type Business struct {
	Name  string `json:"name"`
	State string `json:"state"`
	Note  string `json:"note"`
}

// Register is the whole data file.
type Register struct {
	Business    Business     `json:"business"`
	Tiers       Tiers        `json:"tiers"`
	NextID      int          `json:"nextId"`
	Instruments []Instrument `json:"instruments"`
}

// New starts an empty register with the default reminder tiers.
func New() *Register {
	return &Register{Tiers: DefaultTiers(), NextID: 1, Instruments: []Instrument{}}
}

// effectiveInterval returns the interval in months this instrument is tracked
// on, its basis, and the source behind it. An owner-set interval wins and is
// marked as the owner's; otherwise the shipped default for the type is used.
func (in Instrument) effectiveInterval() (months int, basis IntervalBasis, note, source, srcURL, effDate string) {
	t, ok := TypeByCode(in.Type)
	if in.IntervalMonths > 0 {
		basis = BasisOwner
		months = in.IntervalMonths
		if ok {
			note, source, srcURL, effDate = t.Note, t.Source, t.SourceURL, t.EffectiveDate
		}
		return
	}
	if ok {
		return t.Months, t.Basis, t.Note, t.Source, t.SourceURL, t.EffectiveDate
	}
	// A type the tool ships no default for: nothing to go on until the owner
	// sets an interval or enters the certificate date.
	return 0, BasisUnsettled, "This tool ships no interval for this instrument type — set one, or enter the date on the certificate.", "", "", ""
}

// derivedDue is the due date worked out from the last verification and the
// interval. It is zero when either is missing.
func (in Instrument) derivedDue() Date {
	months, _, _, _, _, _ := in.effectiveInterval()
	if in.LastVerifiedOn.Zero() || months <= 0 {
		return Date{}
	}
	return AddMonths(in.LastVerifiedOn, months)
}

// DueOn is the date the next reverification is due: the certificate date if the
// owner entered one, otherwise the date worked out from the interval.
func (in Instrument) DueOn() Date {
	if !in.DueOverride.Zero() {
		return in.DueOverride
	}
	return in.derivedDue()
}

// Provisional reports that the due date in use rests on an interval this tool is
// not sure of. It is cleared the moment the owner enters the certificate's own
// next-verification date, or sets the interval themselves. A provisional due
// date is shown and used, but flagged — never presented as settled law.
func (in Instrument) Provisional() bool {
	if !in.DueOverride.Zero() {
		return false
	}
	_, basis, _, _, _, _ := in.effectiveInterval()
	return basis == BasisUnsettled
}

// Normalise tidies a register loaded from disk: repairs the tiers, clips text,
// drops an instrument with no type, assigns an id to any row that lacks one,
// de-duplicates by id, and sorts. A data file edited by hand is still a data
// file, and the tool has to cope with one.
func (r *Register) Normalise() {
	r.Tiers = r.Tiers.Normalise()
	r.Business.Name = clip(r.Business.Name)
	r.Business.State = clip(r.Business.State)
	r.Business.Note = clip(r.Business.Note)
	if r.NextID < 1 {
		r.NextID = 1
	}
	// Make sure NextID is past every id already in the file, so a fresh id never
	// collides with a hand-edited one.
	for _, in := range r.Instruments {
		if n, ok := idNumber(in.ID); ok && n >= r.NextID {
			r.NextID = n + 1
		}
	}

	kept := make([]Instrument, 0, len(r.Instruments))
	seen := make(map[string]bool, len(r.Instruments))
	today := Today()
	for _, in := range r.Instruments {
		in.canonicalise()
		in.clamp()
		// A verification is a past event. A last-verification date in the future
		// — a slipped digit, or a hand-edited or replace-imported row that never
		// went through the form's validation — would push the due date out by
		// years and read as "in order". Blank it so the instrument reads "no due
		// date, needs action" instead of a false green. Done here, not in clamp(),
		// so the merge-import path still reports such a row as an explicit warning
		// rather than silently blanking it.
		if !in.LastVerifiedOn.Zero() && in.LastVerifiedOn.After(today) {
			in.LastVerifiedOn = Date{}
		}
		if in.Type == "" {
			continue
		}
		if in.ID == "" || seen[in.ID] {
			in.ID = r.assignID()
		}
		seen[in.ID] = true
		kept = append(kept, in)
		if len(kept) >= MaxInstruments {
			break
		}
	}
	r.Instruments = kept
	r.sort()
}

func (r *Register) assignID() string {
	id := fmt.Sprintf("inst-%d", r.NextID)
	r.NextID++
	return id
}

func idNumber(id string) (int, bool) {
	if !strings.HasPrefix(id, "inst-") {
		return 0, false
	}
	n := 0
	rest := id[len("inst-"):]
	if rest == "" {
		return 0, false
	}
	for _, c := range rest {
		if c < '0' || c > '9' {
			return 0, false
		}
		n = n*10 + int(c-'0')
	}
	return n, true
}

// canonicalise tidies one instrument without losing anything the owner meant.
// It never changes a date, a flag or a figure, so it is safe on the way in from
// a form.
func (in *Instrument) canonicalise() {
	in.Type = TypeCode(strings.ToLower(strings.TrimSpace(string(in.Type))))
	in.Client = clip(in.Client)
	in.Make = clip(in.Make)
	in.Serial = clip(in.Serial)
	in.AccuracyClass = clip(in.AccuracyClass)
	in.State = clip(in.State)
	in.Location = clip(in.Location)
	in.CertNumber = clip(in.CertNumber)
	in.VerifierName = clip(in.VerifierName)
	in.ReverifyReason = clip(in.ReverifyReason)
	in.DocRef = clip(in.DocRef)
	in.Notes = clip(in.Notes)
	in.Capacity.Value = strings.TrimSpace(in.Capacity.Value)
	in.Capacity.Unit = strings.TrimSpace(in.Capacity.Unit)
}

// clamp is the lossy half: it forces a figure into range and blanks a value it
// cannot make sense of. It belongs only on the load path, where a hand-edited
// file has to be made usable; a form is validated and refused instead, so the
// owner is told rather than overruled.
func (in *Instrument) clamp() {
	if in.IntervalMonths < 0 {
		in.IntervalMonths = 0
	}
	if in.IntervalMonths > MaxIntervalMonths {
		in.IntervalMonths = MaxIntervalMonths
	}
	if !in.LastVerifiedOn.Zero() && boundYear(in.LastVerifiedOn, "last verification date") != nil {
		in.LastVerifiedOn = Date{}
	}
	if !in.DueOverride.Zero() && boundYear(in.DueOverride, "certificate due date") != nil {
		in.DueOverride = Date{}
	}
	if _, err := ParseQuantity(in.Capacity.Value, in.Capacity.Unit); err != nil {
		in.Capacity = Quantity{}
	}
	if _, err := ParseVerifierKind(string(in.Verifier)); err != nil {
		in.Verifier = VerifierNone
	}
}

// Validate checks an instrument the owner is trying to save. It refuses rather
// than repairs, so a form tells the owner what is wrong instead of quietly
// changing it. asOf is the day of entry, used to refuse a verification dated in
// the future — a verification is a past event, and a future date would push the
// due date out by years with no warning.
func (in Instrument) Validate(asOf Date) error {
	if _, err := ParseTypeCode(string(in.Type)); err != nil {
		return err
	}
	if strings.TrimSpace(in.Client) == "" {
		return fmt.Errorf("every instrument belongs to a client — enter the client's name")
	}
	if _, err := ParseVerifierKind(string(in.Verifier)); err != nil {
		return err
	}
	if _, err := ParseQuantity(in.Capacity.Value, in.Capacity.Unit); err != nil {
		return err
	}
	if err := boundYear(in.LastVerifiedOn, "last verification date"); err != nil {
		return err
	}
	if err := boundYear(in.DueOverride, "certificate due date"); err != nil {
		return err
	}
	if !in.LastVerifiedOn.Zero() && !asOf.Zero() && in.LastVerifiedOn.After(asOf) {
		return fmt.Errorf("the last verification date %s is in the future — a verification is something that has already happened", in.LastVerifiedOn)
	}
	if !in.LastVerifiedOn.Zero() && !in.DueOverride.Zero() && in.DueOverride.Before(in.LastVerifiedOn) {
		return fmt.Errorf("the certificate due date %s is before the verification date %s", in.DueOverride, in.LastVerifiedOn)
	}
	if in.IntervalMonths < 0 || in.IntervalMonths > MaxIntervalMonths {
		return fmt.Errorf("an interval of %d months is not one this tool takes: use 0 to %d", in.IntervalMonths, MaxIntervalMonths)
	}
	return nil
}

func boundYear(d Date, what string) error {
	if d.Zero() {
		return nil
	}
	if d.Year < earliestYear || d.Year > latestYear {
		return fmt.Errorf("the %s %s looks like a typing slip — this tool takes years %d to %d", what, d, earliestYear, latestYear)
	}
	return nil
}

// Put saves an instrument, replacing the one with the same id or adding a new
// one with a fresh id. It validates first, so a rejected edit changes nothing.
func (r *Register) Put(in Instrument, asOf Date) (Instrument, error) {
	in.canonicalise()
	// Store the capacity in its canonical ungrouped form, so "50,000" and
	// "50000" become one stored value that reads back through the same parser.
	// A value that will not parse is left as typed for Validate to report.
	if q, err := ParseQuantity(in.Capacity.Value, in.Capacity.Unit); err == nil {
		in.Capacity = q
	}
	if err := in.Validate(asOf); err != nil {
		return Instrument{}, err
	}
	if in.ID != "" {
		for i, existing := range r.Instruments {
			if existing.ID == in.ID {
				r.Instruments[i] = in
				r.sort()
				return in, nil
			}
		}
	}
	if len(r.Instruments) >= MaxInstruments {
		return Instrument{}, fmt.Errorf("this register already holds %d instruments, which is as many as the tool keeps", MaxInstruments)
	}
	in.ID = r.assignID()
	r.Instruments = append(r.Instruments, in)
	r.sort()
	return in, nil
}

// Remove drops one instrument by id. It reports whether there was one to drop.
func (r *Register) Remove(id string) bool {
	for i, existing := range r.Instruments {
		if existing.ID == id {
			r.Instruments = append(r.Instruments[:i], r.Instruments[i+1:]...)
			return true
		}
	}
	return false
}

// Find looks one instrument up by id.
func (r *Register) Find(id string) (Instrument, bool) {
	for _, existing := range r.Instruments {
		if existing.ID == id {
			return existing, true
		}
	}
	return Instrument{}, false
}

// sort puts the register in a stable, readable order: by client, then by type,
// then by serial.
func (r *Register) sort() {
	order := typeOrder()
	rank := func(in Instrument) int {
		if i, ok := order[in.Type]; ok {
			return i
		}
		return len(order)
	}
	sort.SliceStable(r.Instruments, func(i, j int) bool {
		a, b := r.Instruments[i], r.Instruments[j]
		if ka, kb := normKey(a.Client), normKey(b.Client); ka != kb {
			return ka < kb
		}
		if ra, rb := rank(a), rank(b); ra != rb {
			return ra < rb
		}
		return a.Serial < b.Serial
	})
}

func typeOrder() map[TypeCode]int {
	all := InstrumentTypes()
	out := make(map[TypeCode]int, len(all))
	for i, t := range all {
		out[t.Code] = i
	}
	return out
}

// BoardRow is one line of the worklist: the instrument, its due date, how close
// it is, and the interval it is tracked on with that interval's provenance.
type BoardRow struct {
	Instrument     Instrument    `json:"instrument"`
	DueOn          Date          `json:"dueOn"`
	Status         Status        `json:"status"`
	IntervalMonths int           `json:"intervalMonths"`
	IntervalBasis  IntervalBasis `json:"intervalBasis"`
	IntervalNote   string        `json:"intervalNote"`
	Source         string        `json:"source"`
	SourceURL      string        `json:"sourceUrl"`
	EffectiveDate  string        `json:"effectiveDate"`
	Provisional    bool          `json:"provisional"`
}

func (r *Register) row(in Instrument, asOf Date) BoardRow {
	months, basis, note, source, srcURL, effDate := in.effectiveInterval()
	due := in.DueOn()
	return BoardRow{
		Instrument:     in,
		DueOn:          due,
		Status:         StatusOf(due, asOf, in.ReverifyNow, r.Tiers),
		IntervalMonths: months,
		IntervalBasis:  basis,
		IntervalNote:   note,
		Source:         source,
		SourceURL:      srcURL,
		EffectiveDate:  effDate,
		Provisional:    in.Provisional(),
	}
}

// Board is every instrument, worst first. This is the worklist that answers
// "what do I have to deal with". An optional client filter narrows it.
func (r *Register) Board(asOf Date, client string, allClients bool) []BoardRow {
	want := normKey(client)
	rows := make([]BoardRow, 0, len(r.Instruments))
	for _, in := range r.Instruments {
		if !allClients && normKey(in.Client) != want {
			continue
		}
		rows = append(rows, r.row(in, asOf))
	}
	sort.SliceStable(rows, func(i, j int) bool {
		a, b := rows[i], rows[j]
		if ra, rb := a.Status.rank(), b.Status.rank(); ra != rb {
			return ra < rb
		}
		// soonest due first; rows with no due date sort after those with one
		az, bz := a.DueOn.Zero(), b.DueOn.Zero()
		if az != bz {
			return !az
		}
		if !az && !a.DueOn.Equal(b.DueOn) {
			return a.DueOn.Before(b.DueOn)
		}
		if ka, kb := normKey(a.Instrument.Client), normKey(b.Instrument.Client); ka != kb {
			return ka < kb
		}
		return a.Instrument.Serial < b.Instrument.Serial
	})
	return rows
}

// ClientSummary is one client's slice of the register: the name as first
// recorded, any look-alike spellings found beside it, and the status counts.
type ClientSummary struct {
	Name    string   `json:"name"`
	Aliases []string `json:"aliases"`
	Counts  Counts   `json:"counts"`
}

// Clients rolls the register up by client, matching look-alike spellings so one
// customer is never split across two rows. Where two spellings fold together it
// lists the extra ones as aliases, so the firm can see and fix the typo.
func (r *Register) Clients(asOf Date) []ClientSummary {
	type bucket struct {
		name    string
		aliases []string
		seen    map[string]bool
		rows    []BoardRow
	}
	buckets := map[string]*bucket{}
	var keys []string
	for _, in := range r.Instruments {
		k := normKey(in.Client)
		b := buckets[k]
		if b == nil {
			b = &bucket{name: in.Client, seen: map[string]bool{in.Client: true}}
			buckets[k] = b
			keys = append(keys, k)
		} else if in.Client != b.name && !b.seen[in.Client] {
			b.seen[in.Client] = true
			b.aliases = append(b.aliases, in.Client)
		}
		b.rows = append(b.rows, r.row(in, asOf))
	}
	sort.Strings(keys)
	out := make([]ClientSummary, 0, len(keys))
	for _, k := range keys {
		b := buckets[k]
		out = append(out, ClientSummary{Name: b.name, Aliases: b.aliases, Counts: Summarise(b.rows)})
	}
	return out
}

// VerdictItem names one instrument behind a verdict.
type VerdictItem struct {
	ID     string `json:"id"`
	Client string `json:"client"`
	Label  string `json:"label"`
	Says   string `json:"says"`
}

// Verdict is the headline the worklist opens with: how many instruments on the
// register are past their due date or awaiting reverification after a repair,
// and how many cannot be judged because no due date is recorded. It is always
// stated as being from the register only, and an empty register is never
// reported as "all clear".
type Verdict struct {
	AsOf     Date          `json:"asOf"`
	Total    int           `json:"total"`
	Lapsed   int           `json:"lapsed"`
	NoDate   int           `json:"noDate"`
	DueSoon  int           `json:"dueSoon"`
	Headline string        `json:"headline"`
	Items    []VerdictItem `json:"items"`
}

func label(in Instrument) string {
	t, ok := TypeByCode(in.Type)
	name := string(in.Type)
	if ok {
		name = t.Label
	}
	if in.Serial != "" {
		name += " · " + in.Serial
	}
	return name
}

// CanTrade is the headline verdict over a scope (one client, or all clients).
func (r *Register) CanTrade(asOf Date, client string, allClients bool) Verdict {
	rows := r.Board(asOf, client, allClients)
	v := Verdict{AsOf: asOf, Total: len(rows), Items: []VerdictItem{}}
	for _, row := range rows {
		switch row.Status.Level {
		case LevelOverdue, LevelReverify:
			v.Lapsed++
			v.Items = append(v.Items, VerdictItem{ID: row.Instrument.ID, Client: row.Instrument.Client, Label: label(row.Instrument), Says: row.Status.Label})
		case LevelNoDate:
			v.NoDate++
			v.Items = append(v.Items, VerdictItem{ID: row.Instrument.ID, Client: row.Instrument.Client, Label: label(row.Instrument), Says: row.Status.Label})
		case LevelNotice, LevelWarn, LevelUrgent:
			v.DueSoon++
		}
	}
	switch {
	case v.Total == 0:
		v.Headline = "No instruments on this register yet. Add one to start tracking its reverification due date."
	case v.Lapsed == 0 && v.NoDate == 0:
		v.Headline = fmt.Sprintf("No instrument here is past its reverification due date as of %s. This is from your register only — an instrument you did not add cannot appear, and a date typed wrongly stays wrong.", asOf)
	default:
		parts := []string{}
		if v.Lapsed > 0 {
			parts = append(parts, fmt.Sprintf("%s past the due date or awaiting reverification after a repair", plural(v.Lapsed, "instrument is", "instruments are")))
		}
		if v.NoDate > 0 {
			parts = append(parts, fmt.Sprintf("%s no due date recorded and cannot be judged either way", plural(v.NoDate, "instrument has", "instruments have")))
		}
		v.Headline = upperFirst(strings.Join(parts, "; ")) + ". Using a weighing or measuring instrument in trade with a lapsed Legal Metrology stamp is an offence under the Legal Metrology Act 2009 — act on these before the instrument is used again."
	}
	return v
}

func upperFirst(s string) string {
	r := []rune(s)
	if len(r) == 0 {
		return s
	}
	r[0] = unicode.ToUpper(r[0])
	return string(r)
}

// SuggestDue works a due date out from the type's interval and a verification
// date, so the owner does not have to count months. The certificate date always
// wins over this, and a provisional flag marks a type whose interval is not
// settled.
func (r *Register) SuggestDue(typeCode TypeCode, intervalMonths int, lastVerified Date) (due Date, found bool, provisional bool, note string) {
	probe := Instrument{Type: typeCode, IntervalMonths: intervalMonths, LastVerifiedOn: lastVerified}
	months, basis, typeNote, _, _, _ := probe.effectiveInterval()
	if lastVerified.Zero() {
		return Date{}, false, false, "enter the last verification date first"
	}
	if months <= 0 {
		return Date{}, false, false, "this tool ships no interval for this instrument type — set one, or enter the date on the certificate"
	}
	return AddMonths(lastVerified, months), true, basis == BasisUnsettled, typeNote
}

// clip trims a free-text field, drops control characters and caps the length,
// so no single pasted paragraph can distort the data file or break a CSV.
func clip(s string) string {
	s = strings.TrimSpace(s)
	s = strings.Map(func(r rune) rune {
		if r == '\n' || r == '\t' {
			return ' '
		}
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, s)
	s = strings.Join(strings.Fields(s), " ")
	if len([]rune(s)) <= MaxTextLen {
		return s
	}
	return string([]rune(s)[:MaxTextLen])
}
