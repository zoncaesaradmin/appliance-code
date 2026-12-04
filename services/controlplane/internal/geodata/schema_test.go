package geodata

import (
	"os"
	"strings"
	"testing"
)

func TestSplitSQLKeepsFunctionBodiesIntact(t *testing.T) {
	statements, err := splitSQL(schemaSQL)
	if err != nil {
		t.Fatal(err)
	}
	var saveZone string
	var recorded bool
	for _, statement := range statements {
		if strings.Contains(statement, "CREATE OR REPLACE FUNCTION api.save_zone") {
			saveZone = statement
		}
		if strings.Contains(statement, "'006_zone_scope.sql'") {
			recorded = true
		}
	}
	if !strings.Contains(saveZone, "RETURN result;") {
		t.Fatal("save_zone function was split on an interior semicolon")
	}
	if !recorded {
		t.Fatal("schema script does not record 006_zone_scope.sql")
	}
}

func TestEmbeddedSchemaMatchesChart(t *testing.T) {
	chart, err := os.ReadFile("../../../../deploy/charts/appliance-control-plane/files/geo-migrations.sql")
	if err != nil {
		t.Fatal(err)
	}
	if string(chart) != schemaSQL {
		t.Fatal("embedded geo schema drifted from the chart migration")
	}
}

func TestZoneViewAppendsNewColumnsAfterExistingColumns(t *testing.T) {
	statements, err := splitSQL(schemaSQL)
	if err != nil {
		t.Fatal(err)
	}
	var view string
	for _, statement := range statements {
		if strings.HasPrefix(statement, "CREATE OR REPLACE VIEW api.zones AS") {
			view = statement
			break
		}
	}
	if view == "" {
		t.Fatal("api.zones view is missing")
	}

	columns := []string{
		"ST_AsGeoJSON(boundary)::json AS geometry",
		"ST_AsGeoJSON(center)::json AS centroid",
		"ST_AsGeoJSON(ST_PointOnSurface(boundary))::json AS representative_point",
		"ST_Area(boundary::geography) AS area_sq_m",
		"ST_Perimeter(boundary::geography) AS perimeter_m",
		"ST_AsGeoJSON(center)::json AS center",
		"center_latitude",
		"center_longitude",
		"operator_account_id",
		"zone_type",
		"access_scope",
	}
	position := 0
	for _, column := range columns {
		next := strings.Index(view[position:], column)
		if next < 0 {
			t.Fatalf("api.zones column %q is missing or out of order", column)
		}
		position += next + len(column)
	}
}

func TestZoneImportPreservesSharedOwnership(t *testing.T) {
	if !strings.Contains(schemaSQL, "access_scope <> 'platform_shared'") {
		t.Fatal("zone import must not delete platform-shared zones")
	}
	if !strings.Contains(schemaSQL, "treat an empty snapshot as a safe") {
		t.Fatal("zone import must not clear the operator account on an empty visible snapshot")
	}
	if !strings.Contains(schemaSQL, "Zone snapshot attempts to change ownership") {
		t.Fatal("zone import must reject stable-ID ownership changes")
	}
}

func TestSplitSQLRejectsUnterminatedQuote(t *testing.T) {
	if _, err := splitSQL("SELECT 'unterminated"); err == nil {
		t.Fatal("expected unterminated SQL to be rejected")
	}
}
