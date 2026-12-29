package metrology

import (
	"strings"
	"testing"
)

func sampleWeighbridge() Instrument {
	return Instrument{
		Client:         "ABC Traders",
		Type:           TypeWeighbridge,
		Serial:         "WB-1",
		LastVerifiedOn: MustParseDate("2026-01-15"),
	}
}

// Honesty-risk 1: the weighbridge and the electronic scale are NOT named in the
// amended rule, so their interval is this tool's reading and must be flagged
// provisional — never shown as settled law. Entering the certificate's own due
// date clears the flag.
func TestProvisionalInterval(t *testing.T) {
	wb := sampleWeighbridge()
	if got := wb.DueOn(); got != MustParseDate("2027-01-15") {
		t.Errorf("weighbridge due = %s, want 2027-01-15 (12-month residual)", got)
	}
	if !wb.Provisional() {
		t.Error("a weighbridge on the default interval must be provisional")
	}
	months, basis, _, _, _, _ := wb.effectiveInterval()
	if months != 12 || basis != BasisUnsettled {
		t.Errorf("weighbridge interval = %d/%s, want 12/unsettled", months, basis)
	}

	// A settled type is not provisional.
	weight := Instrument{Type: TypeWeight, LastVerifiedOn: MustParseDate("2026-01-15")}
	if weight.Provisional() {
		t.Error("a standard weight on a sourced 24-month interval must not be provisional")
	}
	if got := weight.DueOn(); got != MustParseDate("2028-01-15") {
		t.Errorf("weight due = %s, want 2028-01-15 (24 months)", got)
	}

	// Entering the certificate date clears the provisional flag and wins over
	// the derived date.
	wb.DueOverride = MustParseDate("2027-06-30")
	if wb.Provisional() {
		t.Error("entering the certificate due date must clear the provisional flag")
	}
	if got := wb.DueOn(); got != MustParseDate("2027-06-30") {
		t.Errorf("certificate due date should win, got %s", got)
	}

	// An owner-set interval is the owner's assertion, not provisional.
	owned := Instrument{Type: TypeWeighbridge, IntervalMonths: 12, LastVerifiedOn: MustParseDate("2026-01-15")}
	if owned.Provisional() {
		t.Error("an owner-set interval should not be provisional")
	}
	if _, b, _, _, _, _ := owned.effectiveInterval(); b != BasisOwner {
		t.Error("an owner-set interval should carry the owner basis")
	}
}

// Honesty-risk 2 (status half): a stamp is valid through the whole of its due
// day, so the due day itself is not overdue; the day after is.
func TestStatusValidThroughDueDay(t *testing.T) {
	tiers := DefaultTiers()
	due := MustParseDate("2027-01-15")

	onDay := StatusOf(due, due, false, tiers)
	if onDay.Level == LevelOverdue {
		t.Error("on the due day the instrument must not be overdue")
	}
	if onDay.DaysLeft != 0 {
		t.Errorf("on the due day DaysLeft = %d, want 0", onDay.DaysLeft)
	}

	dayAfter := StatusOf(due, MustParseDate("2027-01-16"), false, tiers)
	if dayAfter.Level != LevelOverdue {
		t.Errorf("the day after the due day must be overdue, got %s", dayAfter.Level)
	}

	// tier boundaries are inclusive
	if s := StatusOf(due, AddMonths(due, 0), false, tiers); s.Level != LevelUrgent {
		t.Errorf("0 days left should be urgent, got %s", s.Level)
	}
}

// Honesty-risk 3: an instrument with no due date must never read as in order,
// and an empty register must never read as "all clear".
func TestNoDateNeverReadsClear(t *testing.T) {
	bare := Instrument{Type: TypeWeighbridge, Client: "X"} // no last-verified, no override
	st := StatusOf(bare.DueOn(), MustParseDate("2026-06-01"), false, DefaultTiers())
	if st.Level != LevelNoDate {
		t.Errorf("a no-date instrument status = %s, want noDate", st.Level)
	}
	if !st.NeedsAction() {
		t.Error("a no-date instrument must need action, never green")
	}
	if st.Colour == "green" {
		t.Error("a no-date instrument must not be green")
	}

	r := New()
	v := r.CanTrade(MustParseDate("2026-06-01"), "", true)
	if v.Total != 0 {
		t.Fatalf("empty register total = %d", v.Total)
	}
	if v.Lapsed != 0 {
		t.Error("empty register should report nothing lapsed")
	}
	// The empty-register headline must prompt to add, not reassure.
	if !strings.Contains(v.Headline, "Add one") {
		t.Errorf("empty-register headline should prompt to add, got %q", v.Headline)
	}
}

// Honesty-risk 3 continued: a register of one no-date instrument is not "all
// clear" — the verdict must surface it.
func TestVerdictSurfacesNoDate(t *testing.T) {
	r := New()
	if _, err := r.Put(Instrument{Client: "Acme", Type: TypeWeighbridge}, MustParseDate("2026-06-01")); err != nil {
		t.Fatal(err)
	}
	v := r.CanTrade(MustParseDate("2026-06-01"), "", true)
	if v.NoDate != 1 {
		t.Errorf("NoDate = %d, want 1", v.NoDate)
	}
	if !strings.Contains(v.Headline, "cannot be judged") {
		t.Errorf("a no-date instrument must be called out, got %q", v.Headline)
	}
}

// Honesty-risk 5: reverify-after-repair must force the instrument due now, even
// when the interval arithmetic says there is time left.
func TestReverifyNowOverride(t *testing.T) {
	in := Instrument{
		Type:           TypeWeight,
		Client:         "Acme",
		LastVerifiedOn: MustParseDate("2026-01-15"), // 24 months -> due 2028
		ReverifyNow:    true,
		ReverifyReason: "repaired load cell",
	}
	asOf := MustParseDate("2026-06-01")
	st := StatusOf(in.DueOn(), asOf, in.ReverifyNow, DefaultTiers())
	if st.Level != LevelReverify {
		t.Errorf("status = %s, want reverify", st.Level)
	}
	if !st.NeedsAction() || st.Colour != "red" {
		t.Error("a reverify-now instrument must need action and read red")
	}

	// It must sort to the very top of the worklist, above an instrument with
	// time to spare.
	r := New()
	if _, err := r.Put(in, asOf); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Put(Instrument{Type: TypeWeight, Client: "Acme", Serial: "fine", LastVerifiedOn: MustParseDate("2026-05-01")}, asOf); err != nil {
		t.Fatal(err)
	}
	rows := r.Board(asOf, "", true)
	if rows[0].Status.Level != LevelReverify {
		t.Errorf("worklist top = %s, want reverify", rows[0].Status.Level)
	}
}

// Honesty-risk 4: a verification dated in the future, or a typo year, must be
// refused rather than quietly producing a due date years away.
func TestValidateRejectsBadDates(t *testing.T) {
	asOf := MustParseDate("2026-06-01")
	future := Instrument{Type: TypeWeight, Client: "Acme", LastVerifiedOn: MustParseDate("2027-01-01")}
	if err := future.Validate(asOf); err == nil {
		t.Error("a future verification date must be refused")
	}
	typo := Instrument{Type: TypeWeight, Client: "Acme", LastVerifiedOn: MustParseDate("0226-01-01")}
	if err := typo.Validate(asOf); err == nil {
		t.Error("a year outside the accepted range must be refused")
	}
	backwards := Instrument{Type: TypeWeight, Client: "Acme", LastVerifiedOn: MustParseDate("2026-01-15"), DueOverride: MustParseDate("2025-01-15")}
	if err := backwards.Validate(asOf); err == nil {
		t.Error("a certificate due date before the verification date must be refused")
	}
	missingClient := Instrument{Type: TypeWeight}
	if err := missingClient.Validate(asOf); err == nil {
		t.Error("an instrument without a client must be refused")
	}
}

// Honesty-risk 5: a future last-verification date must never read as "in order".
// The form and merge-import paths refuse it (TestValidateRejectsBadDates), but a
// replace-import or a hand-edited/restored data file reaches the register only
// through Normalise. A future date there pushed the due date out by years and
// read OK/green; Normalise must blank it so the instrument reads "no due date,
// needs action" instead.
func TestNormaliseBlanksFutureVerification(t *testing.T) {
	r := New()
	future := AddMonths(Today(), 12) // a year from now: clearly not a past event
	r.Instruments = []Instrument{{ID: "inst-1", Client: "Zeta", Type: TypeWeight, LastVerifiedOn: future}}
	r.Normalise()
	if len(r.Instruments) != 1 {
		t.Fatalf("instrument dropped by Normalise; want it kept with a blank date")
	}
	in := r.Instruments[0]
	if !in.LastVerifiedOn.Zero() {
		t.Fatalf("a future last-verification date (%s) survived Normalise", in.LastVerifiedOn)
	}
	if st := StatusOf(in.DueOn(), Today(), in.ReverifyNow, r.Tiers); st.Level != LevelNoDate {
		t.Fatalf("future-dated instrument reads %s, want noDate (never a false OK)", st.Level)
	}
	// A genuinely past verification date must be left untouched.
	past := AddMonths(Today(), -1)
	r2 := New()
	r2.Instruments = []Instrument{{ID: "inst-1", Client: "Zeta", Type: TypeWeight, LastVerifiedOn: past}}
	r2.Normalise()
	if r2.Instruments[0].LastVerifiedOn.Zero() {
		t.Fatal("a past verification date must not be blanked")
	}
}

// Honesty-risk 7: look-alike client spellings must fold into one customer, so
// the per-client rollup never splits a client in two and reports "nothing" for
// half their instruments.
func TestClientLookAlikeGrouping(t *testing.T) {
	r := New()
	asOf := MustParseDate("2026-06-01")
	for _, name := range []string{"ABC Traders", "abc  traders", "A.B.C. Traders"} {
		if _, err := r.Put(Instrument{Client: name, Type: TypeWeight, LastVerifiedOn: asOf}, asOf); err != nil {
			t.Fatal(err)
		}
	}
	clients := r.Clients(asOf)
	if len(clients) != 1 {
		t.Fatalf("look-alike clients split into %d rows, want 1", len(clients))
	}
	if clients[0].Counts.Total != 3 {
		t.Errorf("grouped client total = %d, want 3", clients[0].Counts.Total)
	}
	if len(clients[0].Aliases) != 2 {
		t.Errorf("aliases = %v, want two look-alikes listed", clients[0].Aliases)
	}
}

func TestPutAssignsIDAndReplaces(t *testing.T) {
	r := New()
	asOf := MustParseDate("2026-06-01")
	saved, err := r.Put(Instrument{Client: "Acme", Type: TypeWeight, Serial: "A"}, asOf)
	if err != nil {
		t.Fatal(err)
	}
	if saved.ID == "" {
		t.Fatal("Put should assign an id")
	}
	if len(r.Instruments) != 1 {
		t.Fatalf("register holds %d, want 1", len(r.Instruments))
	}
	// Editing by the same id replaces rather than adds.
	saved.Serial = "A-renamed"
	if _, err := r.Put(saved, asOf); err != nil {
		t.Fatal(err)
	}
	if len(r.Instruments) != 1 {
		t.Fatalf("editing added a row; register holds %d, want 1", len(r.Instruments))
	}
	if r.Instruments[0].Serial != "A-renamed" {
		t.Error("edit did not take")
	}
	if !r.Remove(saved.ID) {
		t.Error("Remove should find the instrument")
	}
	if len(r.Instruments) != 0 {
		t.Error("Remove did not drop the instrument")
	}
}
