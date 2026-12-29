package metrology

import (
	"encoding/csv"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// The register comes out as CSV, because a spreadsheet is where a small firm
// already keeps its client list, and a printed worklist is what somebody carries
// on the day. Import is the same shape as export, so a register can be edited in
// a spreadsheet and brought back. The derived columns (due_on, status) are
// written for reading and ignored on import — a stored due date would be a
// second copy of the arithmetic, free to drift.

var registerHeader = []string{
	"id", "client", "type", "make", "serial",
	"capacity_value", "capacity_unit", "accuracy_class", "state", "location",
	"last_verified_on", "cert_number", "verifier", "verifier_name",
	"interval_months", "due_override", "reverify_now", "reverify_reason",
	"document_reference", "notes",
	"due_on", "status", "interval_basis",
}

// WriteRegisterCSV writes the whole register, with the derived due date and
// status in the last columns for reading.
func WriteRegisterCSV(w io.Writer, r *Register, asOf Date) error {
	out := csv.NewWriter(w)
	if err := out.Write(registerHeader); err != nil {
		return err
	}
	for _, in := range r.Instruments {
		row := r.row(in, asOf)
		status := row.Status.Label
		if row.Provisional {
			status += " (interval not settled)"
		}
		record := []string{
			in.ID,
			in.Client,
			string(in.Type),
			in.Make,
			in.Serial,
			in.Capacity.Value,
			in.Capacity.Unit,
			in.AccuracyClass,
			in.State,
			in.Location,
			in.LastVerifiedOn.String(),
			in.CertNumber,
			string(in.Verifier),
			in.VerifierName,
			strconv.Itoa(in.IntervalMonths),
			in.DueOverride.String(),
			yesNo(in.ReverifyNow),
			in.ReverifyReason,
			in.DocRef,
			in.Notes,
			row.DueOn.String(),
			status,
			string(row.IntervalBasis),
		}
		if err := out.Write(record); err != nil {
			return err
		}
	}
	out.Flush()
	return out.Error()
}

// ReadRegisterCSV reads a register back from the export shape. It returns the
// instruments it could read and a warning for every line it could not, rather
// than refusing the whole file for one bad date — a spreadsheet round trip
// almost always has one. The future-date check is left to the caller, which
// knows what day it is.
func ReadRegisterCSV(src io.Reader) ([]Instrument, []string, error) {
	in := csv.NewReader(src)
	in.FieldsPerRecord = -1
	in.TrimLeadingSpace = true

	records, err := in.ReadAll()
	if err != nil {
		return nil, nil, fmt.Errorf("that does not read as a CSV file: %w", err)
	}
	if len(records) == 0 {
		return nil, nil, fmt.Errorf("the file is empty")
	}

	index := map[string]int{}
	for i, name := range records[0] {
		index[strings.ToLower(strings.TrimSpace(name))] = i
	}
	if _, ok := index["type"]; !ok {
		return nil, nil, fmt.Errorf("the first line has no \"type\" column, so this is not a register export")
	}

	field := func(row []string, name string) string {
		i, ok := index[name]
		if !ok || i >= len(row) {
			return ""
		}
		return strings.TrimSpace(row[i])
	}

	var out []Instrument
	var warnings []string
	for n, row := range records[1:] {
		line := n + 2
		if isBlank(row) {
			continue
		}
		typeCode, err := ParseTypeCode(field(row, "type"))
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("line %d skipped: %v", line, err))
			continue
		}
		lastVerified, err := ParseDate(field(row, "last_verified_on"))
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("line %d: %v — last verification date left empty", line, err))
		}
		dueOverride, err := ParseDate(field(row, "due_override"))
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("line %d: %v — certificate due date left empty", line, err))
		}
		verifier, err := ParseVerifierKind(field(row, "verifier"))
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("line %d: %v — verifier left blank", line, err))
		}
		capacity, err := ParseQuantity(field(row, "capacity_value"), field(row, "capacity_unit"))
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("line %d: %v — capacity left blank", line, err))
			capacity = Quantity{}
		}

		instrument := Instrument{
			ID:             field(row, "id"),
			Client:         field(row, "client"),
			Type:           typeCode,
			Make:           field(row, "make"),
			Serial:         field(row, "serial"),
			Capacity:       capacity,
			AccuracyClass:  field(row, "accuracy_class"),
			State:          field(row, "state"),
			Location:       field(row, "location"),
			LastVerifiedOn: lastVerified,
			CertNumber:     field(row, "cert_number"),
			Verifier:       verifier,
			VerifierName:   field(row, "verifier_name"),
			IntervalMonths: number(field(row, "interval_months")),
			DueOverride:    dueOverride,
			ReverifyNow:    truthy(field(row, "reverify_now")),
			ReverifyReason: field(row, "reverify_reason"),
			DocRef:         field(row, "document_reference"),
			Notes:          field(row, "notes"),
		}
		instrument.canonicalise()
		instrument.clamp()
		if err := instrument.Validate(Date{}); err != nil {
			warnings = append(warnings, fmt.Sprintf("line %d skipped: %v", line, err))
			continue
		}
		out = append(out, instrument)
	}
	if len(out) == 0 {
		return nil, warnings, fmt.Errorf("no instrument on that file could be read")
	}
	return out, warnings, nil
}

func isBlank(row []string) bool {
	for _, cell := range row {
		if strings.TrimSpace(cell) != "" {
			return false
		}
	}
	return true
}

func yesNo(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}

func truthy(s string) bool {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "yes", "y", "true", "1":
		return true
	default:
		return false
	}
}

func number(s string) int {
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil || n < 0 {
		return 0
	}
	return n
}
