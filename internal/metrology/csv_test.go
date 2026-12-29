package metrology

import (
	"bytes"
	"testing"
)

func TestCSVRoundTrip(t *testing.T) {
	r := New()
	asOf := MustParseDate("2026-06-01")
	in := []Instrument{
		{Client: "ABC Traders", Type: TypeWeighbridge, Serial: "WB-7", Capacity: Quantity{Value: "50000", Unit: "kg"}, LastVerifiedOn: MustParseDate("2026-01-15"), CertNumber: "LM/2026/991", Verifier: VerifierGATC, VerifierName: "Centre 3"},
		{Client: "Green Fuels", Type: TypeDieselDispenser, Serial: "DD-2", Capacity: Quantity{Value: "0.5", Unit: "L"}, LastVerifiedOn: MustParseDate("2025-11-01"), DueOverride: MustParseDate("2027-11-01")},
	}
	for _, i := range in {
		if _, err := r.Put(i, asOf); err != nil {
			t.Fatal(err)
		}
	}

	var buf bytes.Buffer
	if err := WriteRegisterCSV(&buf, r, asOf); err != nil {
		t.Fatal(err)
	}
	back, warnings, err := ReadRegisterCSV(&buf)
	if err != nil {
		t.Fatalf("read back: %v (warnings %v)", err, warnings)
	}
	if len(warnings) != 0 {
		t.Errorf("unexpected warnings: %v", warnings)
	}
	if len(back) != 2 {
		t.Fatalf("read %d rows, want 2", len(back))
	}

	// Load into a fresh register and compare the material fields.
	fresh := New()
	fresh.Instruments = back
	fresh.Normalise()
	byClient := map[string]Instrument{}
	for _, i := range fresh.Instruments {
		byClient[i.Client] = i
	}
	wb := byClient["ABC Traders"]
	if wb.Type != TypeWeighbridge || wb.Serial != "WB-7" || wb.Capacity.Value != "50000" || wb.Capacity.Unit != "kg" {
		t.Errorf("weighbridge did not round-trip: %+v", wb)
	}
	if wb.LastVerifiedOn != MustParseDate("2026-01-15") || wb.Verifier != VerifierGATC {
		t.Errorf("weighbridge dates/verifier lost: %+v", wb)
	}
	dd := byClient["Green Fuels"]
	if dd.DueOverride != MustParseDate("2027-11-01") {
		t.Errorf("certificate due date lost: %+v", dd)
	}
}

func TestCSVImportReportsBadRow(t *testing.T) {
	// A header plus one good row and one with a broken date.
	csv := "type,client,serial,last_verified_on\nweighbridge,ABC,WB-1,2026-01-15\n,Nobody,,2026-01-15\n"
	rows, warnings, err := ReadRegisterCSV(bytes.NewBufferString(csv))
	if err != nil {
		t.Fatalf("import: %v", err)
	}
	if len(rows) != 1 {
		t.Errorf("read %d rows, want 1 (the blank-type row skipped)", len(rows))
	}
	if len(warnings) == 0 {
		t.Error("the bad row should produce a warning, not silence")
	}
}
