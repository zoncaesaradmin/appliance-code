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
		if strings.Contains(statement, "'005_zone_enrichment.sql'") {
			recorded = true
		}
	}
	if !strings.Contains(saveZone, "RETURN result;") {
		t.Fatal("save_zone function was split on an interior semicolon")
	}
	if !recorded {
		t.Fatal("schema script does not record 005_zone_enrichment.sql")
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

func TestSplitSQLRejectsUnterminatedQuote(t *testing.T) {
	if _, err := splitSQL("SELECT 'unterminated"); err == nil {
		t.Fatal("expected unterminated SQL to be rejected")
	}
}
