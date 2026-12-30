package geodata

import (
	"context"
	"database/sql"
	_ "embed"
	"errors"
	"fmt"
	"strings"
)

// schemaSQL is the same latest script the appliance chart applies before Geo
// starts. The process also applies it on startup so clean local/test databases
// use the same schema as the appliance.
//
//go:embed schema.sql
var schemaSQL string

func EnsureSchema(ctx context.Context, db *sql.DB) error {
	if db == nil {
		return errors.New("geo database is required")
	}
	statements, err := splitSQL(schemaSQL)
	if err != nil {
		return err
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(hashtextextended('zon:geo-schema', 0))"); err != nil {
		return fmt.Errorf("acquire Geo schema lock: %w", err)
	}
	for index, statement := range statements {
		if _, err := tx.ExecContext(ctx, statement); err != nil {
			return fmt.Errorf("apply geo schema statement %d (%s): %w", index+1, sqlPreview(statement), err)
		}
	}
	return tx.Commit()
}

func sqlPreview(statement string) string {
	statement = strings.Join(strings.Fields(statement), " ")
	if len(statement) > 80 {
		return statement[:80]
	}
	return statement
}

func splitSQL(script string) ([]string, error) {
	var statements []string
	var current strings.Builder
	inSingle := false
	dollar := ""
	for i := 0; i < len(script); i++ {
		if dollar == "" && !inSingle && script[i] == '-' && i+1 < len(script) && script[i+1] == '-' {
			for i < len(script) && script[i] != '\n' {
				i++
			}
			continue
		}
		if dollar != "" {
			if strings.HasPrefix(script[i:], dollar) {
				current.WriteString(dollar)
				i += len(dollar) - 1
				dollar = ""
				continue
			}
			current.WriteByte(script[i])
			continue
		}
		if inSingle {
			current.WriteByte(script[i])
			if script[i] == '\'' {
				if i+1 < len(script) && script[i+1] == '\'' {
					current.WriteByte('\'')
					i++
					continue
				}
				inSingle = false
			}
			continue
		}
		if script[i] == '\'' {
			inSingle = true
			current.WriteByte(script[i])
			continue
		}
		if script[i] == '$' {
			if tag, ok := dollarQuote(script[i:]); ok {
				dollar = tag
				current.WriteString(tag)
				i += len(tag) - 1
				continue
			}
		}
		if script[i] == ';' {
			if statement := strings.TrimSpace(current.String()); statement != "" {
				statements = append(statements, statement)
			}
			current.Reset()
			continue
		}
		current.WriteByte(script[i])
	}
	if inSingle || dollar != "" {
		return nil, errors.New("geo schema sql is unterminated")
	}
	if statement := strings.TrimSpace(current.String()); statement != "" {
		statements = append(statements, statement)
	}
	return statements, nil
}

func dollarQuote(script string) (string, bool) {
	if !strings.HasPrefix(script, "$") {
		return "", false
	}
	for i := 1; i < len(script); i++ {
		if script[i] == '$' {
			return script[:i+1], true
		}
		c := script[i]
		if (c < 'a' || c > 'z') && (c < 'A' || c > 'Z') && (c < '0' || c > '9') && c != '_' {
			return "", false
		}
	}
	return "", false
}
