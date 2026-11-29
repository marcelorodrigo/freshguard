package importer

import (
	"fmt"
	"io"
	"sort"
	"text/tabwriter"
)

// The three statuses a check can report. A failure is the only one that stops
// the import; "inform" names a check worth reading but not worth refusing.
const (
	statusOK     = "ok"
	statusFail   = "fail"
	statusInform = "inform"
)

// Report is the proof an import prints: what the export held, what landed in
// the database, and every row the run had to repair or drop.
type Report struct {
	Tables    []TableReport
	Quantity  QuantityReport
	Orphans   []OrphanReport
	Repairs   Repairs
	Locations []LocationReport
}

// TableReport is one exported table compared with its imported rows.
type TableReport struct {
	Name string
	// Exported is the manifest's count, except for tags, which the old schema
	// kept in a JSON column and the importer counts itself.
	Exported int
	Imported int
	// Dropped counts rows the run threw away, plus the tag edges it merged.
	Dropped int
}

// Status is ok when every exported row either landed or was counted as
// dropped.
func (t TableReport) Status() string {
	if t.Imported+t.Dropped == t.Exported {
		return statusOK
	}
	return statusFail
}

// QuantityReport compares each item's stored quantity with the sum of its
// batches.
type QuantityReport struct {
	Checked    int
	Mismatches []QuantityMismatch
}

// QuantityMismatch is one item whose old quantity had drifted from its stock.
type QuantityMismatch struct {
	ItemID   string
	ItemName string
	Exported int
	Imported int
}

// Status is ok with no drift, and inform with drift: the old observer wrote
// the wrong number, which is exactly the bug the new schema removes.
func (q QuantityReport) Status() string {
	if len(q.Mismatches) == 0 {
		return statusOK
	}
	return statusInform
}

// OrphanReport is a referential check across the imported rows.
type OrphanReport struct {
	Name  string
	Count int
	// Inform marks a non-zero count that is expected rather than a failure,
	// such as items that legitimately have no batches.
	Inform bool
}

// Status is ok at zero, inform for an expected non-zero count, and fail
// otherwise.
func (o OrphanReport) Status() string {
	switch {
	case o.Count == 0:
		return statusOK
	case o.Inform:
		return statusInform
	default:
		return statusFail
	}
}

// LocationReport is the batch count of one location on both sides.
type LocationReport struct {
	Name     string
	Exported int
	Imported int
}

// Status is ok when every exported batch of the location landed.
func (l LocationReport) Status() string {
	if l.Imported == l.Exported {
		return statusOK
	}
	return statusFail
}

// OK reports whether every check passed. A quantity drift or an item without
// batches is not a failure; a missing row is.
func (r Report) OK() bool {
	for _, table := range r.Tables {
		if table.Status() == statusFail {
			return false
		}
	}
	for _, orphan := range r.Orphans {
		if orphan.Status() == statusFail {
			return false
		}
	}
	for _, location := range r.Locations {
		if location.Status() == statusFail {
			return false
		}
	}
	return true
}

// Write prints the report in the layout docs/import.md documents.
func (r Report) Write(w io.Writer) error {
	out := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)

	r.writeTables(out)
	r.writeQuantity(out)
	r.writeOrphans(out)
	r.writeRepairs(out)
	r.writeLocations(out)

	return out.Flush()
}

func (r Report) writeTables(out io.Writer) {
	fmt.Fprintln(out, "table\texported\timported\tdropped\tstatus")
	for _, table := range r.Tables {
		fmt.Fprintf(out, "%s\t%d\t%d\t%d\t%s\n",
			table.Name, table.Exported, table.Imported, table.Dropped, table.Status())
	}
}

func (r Report) writeQuantity(out io.Writer) {
	fmt.Fprintln(out)
	fmt.Fprintln(out, "quantity\tchecked\tmismatched\tstatus")
	fmt.Fprintf(out, "items\t%d\t%d\t%s\n",
		r.Quantity.Checked, len(r.Quantity.Mismatches), r.Quantity.Status())

	for _, mismatch := range r.Quantity.Mismatches {
		fmt.Fprintf(out, "\t%s (%s): exported %d, computed %d\n",
			mismatch.ItemName, mismatch.ItemID, mismatch.Exported, mismatch.Imported)
	}
}

func (r Report) writeOrphans(out io.Writer) {
	fmt.Fprintln(out)
	fmt.Fprintln(out, "orphans\tcount\tstatus")
	for _, orphan := range r.Orphans {
		fmt.Fprintf(out, "%s\t%d\t%s\n", orphan.Name, orphan.Count, orphan.Status())
	}
}

// writeRepairs names each repair that happened, and is silent when none did.
func (r Report) writeRepairs(out io.Writer) {
	if r.Repairs.Total() == 0 {
		return
	}

	fmt.Fprintln(out)
	fmt.Fprintln(out, "repairs\tcount")
	for _, repair := range []struct {
		name  string
		count int
	}{
		{"location parents cleared", r.Repairs.ParentsCleared},
		{"batches quantity non-positive", r.Repairs.NonPositive},
		{"batches missing item", r.Repairs.MissingItem},
		{"batches missing location", r.Repairs.MissingLocation},
		{"batches unusable date", r.Repairs.UnusableDate},
	} {
		if repair.count > 0 {
			fmt.Fprintf(out, "%s\t%d\n", repair.name, repair.count)
		}
	}
}

func (r Report) writeLocations(out io.Writer) {
	if len(r.Locations) == 0 {
		return
	}

	fmt.Fprintln(out)
	fmt.Fprintln(out, "per location\texported\timported\tstatus")
	for _, location := range r.Locations {
		fmt.Fprintf(out, "%s (batches)\t%d\t%d\t%s\n",
			location.Name, location.Exported, location.Imported, location.Status())
	}
}

// locationReports pairs each exported location with the batches that landed
// under it, ordered by name then id so two runs print the same report.
func locationReports(locations []Location, exported map[ID]int, imported map[ID]int) []LocationReport {
	ordered := append([]Location(nil), locations...)
	sort.Slice(ordered, func(i, j int) bool {
		if ordered[i].Name != ordered[j].Name {
			return ordered[i].Name < ordered[j].Name
		}
		return ordered[i].ID < ordered[j].ID
	})

	reports := make([]LocationReport, 0, len(ordered))
	for _, location := range ordered {
		reports = append(reports, LocationReport{
			Name:     location.Name,
			Exported: exported[location.ID],
			Imported: imported[location.ID],
		})
	}

	return reports
}
