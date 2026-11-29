package httpapi

import "github.com/marcelorodrigo/freshguard/internal/importer"

type migrationResponse struct {
	DryRun    bool                `json:"dry_run"`
	OK        bool                `json:"ok"`
	Tables    []migrationTable    `json:"tables"`
	Quantity  migrationQuantity   `json:"quantity"`
	Orphans   []migrationOrphan   `json:"orphans"`
	Locations []migrationLocation `json:"locations"`
	Repairs   []migrationRepair   `json:"repairs"`
	// Accounts is the reset links of a committed run, and null for a dry run.
	Accounts []migrationAccount `json:"accounts"`
	// MaintenanceError reports housekeeping that failed after the data was
	// committed, such as a WAL checkpoint. The import itself succeeded.
	MaintenanceError string `json:"maintenance_error,omitempty"`
}

type migrationTable struct {
	Table    string `json:"table"`
	Exported int    `json:"exported"`
	Imported int    `json:"imported"`
	Dropped  int    `json:"dropped"`
	Status   string `json:"status"`
}

type migrationQuantity struct {
	Checked    int                 `json:"checked"`
	Mismatched int                 `json:"mismatched"`
	Mismatches []migrationMismatch `json:"mismatches,omitempty"`
}

type migrationMismatch struct {
	ItemID   string `json:"item_id"`
	ItemName string `json:"item_name"`
	Exported int    `json:"exported"`
	Computed int    `json:"computed"`
}

type migrationOrphan struct {
	Kind   string `json:"kind"`
	Count  int    `json:"count"`
	Status string `json:"status"`
}

type migrationLocation struct {
	Name     string `json:"name"`
	Exported int    `json:"exported"`
	Imported int    `json:"imported"`
	Status   string `json:"status"`
}

type migrationRepair struct {
	Kind  string `json:"kind"`
	Count int    `json:"count"`
}

type migrationAccount struct {
	Name     string `json:"name"`
	Email    string `json:"email"`
	IsAdmin  bool   `json:"is_admin"`
	ResetURL string `json:"reset_url"`
}

// newMigrationResponse projects the importer's report onto the wire shape
// docs/api.md documents. The statuses travel with the rows so the screen can
// colour a line without knowing the rules.
func newMigrationResponse(report importer.Report, dryRun bool, accounts []migrationAccount) migrationResponse {
	response := migrationResponse{
		DryRun:    dryRun,
		OK:        report.OK(),
		Tables:    make([]migrationTable, 0, len(report.Tables)),
		Orphans:   make([]migrationOrphan, 0, len(report.Orphans)),
		Locations: make([]migrationLocation, 0, len(report.Locations)),
		Repairs:   make([]migrationRepair, 0),
		Accounts:  accounts,
		Quantity: migrationQuantity{
			Checked:    report.Quantity.Checked,
			Mismatched: len(report.Quantity.Mismatches),
		},
	}

	for _, table := range report.Tables {
		response.Tables = append(response.Tables, migrationTable{
			Table:    table.Name,
			Exported: table.Exported,
			Imported: table.Imported,
			Dropped:  table.Dropped,
			Status:   table.Status(),
		})
	}

	for _, mismatch := range report.Quantity.Mismatches {
		response.Quantity.Mismatches = append(response.Quantity.Mismatches, migrationMismatch{
			ItemID:   mismatch.ItemID,
			ItemName: mismatch.ItemName,
			Exported: mismatch.Exported,
			Computed: mismatch.Imported,
		})
	}

	for _, orphan := range report.Orphans {
		response.Orphans = append(response.Orphans, migrationOrphan{
			Kind:   orphan.Code,
			Count:  orphan.Count,
			Status: orphan.Status(),
		})
	}

	for _, location := range report.Locations {
		response.Locations = append(response.Locations, migrationLocation{
			Name:     location.Name,
			Exported: location.Exported,
			Imported: location.Imported,
			Status:   location.Status(),
		})
	}

	for _, repair := range report.Repairs.List() {
		response.Repairs = append(response.Repairs, migrationRepair{Kind: repair.Code, Count: repair.Count})
	}

	return response
}
