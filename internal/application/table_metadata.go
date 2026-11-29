package application

import (
	"context"
	"database/sql"
	"strings"

	"querylight/internal/database"
)

// Metadata is bounded independently of the result grid. It is descriptive;
// no write permission or future apply authorization is inferred from it.
type metadataReader interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

func tableMetadata(ctx context.Context, conn metadataReader, schema, table string) (*TableMetadata, error) {
	m := &TableMetadata{PrimaryKey: []string{}, Columns: []TableColumn{}}
	var kind string
	if err := conn.QueryRowContext(ctx, "SELECT TABLE_TYPE,COALESCE(ENGINE,'') FROM information_schema.TABLES WHERE BINARY TABLE_SCHEMA=BINARY ? AND BINARY TABLE_NAME=BINARY ?", schema, table).Scan(&kind, &m.Engine); err != nil {
		return nil, err
	}
	rows, err := conn.QueryContext(ctx, `SELECT c.COLUMN_NAME,c.DATA_TYPE,c.IS_NULLABLE,c.EXTRA,c.COLUMN_TYPE,COALESCE(c.COLLATION_NAME,''),
		EXISTS (SELECT 1 FROM information_schema.KEY_COLUMN_USAGE k WHERE BINARY k.TABLE_SCHEMA=BINARY c.TABLE_SCHEMA
			AND BINARY k.TABLE_NAME=BINARY c.TABLE_NAME AND BINARY k.COLUMN_NAME=BINARY c.COLUMN_NAME AND k.CONSTRAINT_NAME='PRIMARY')
		FROM information_schema.COLUMNS c WHERE BINARY c.TABLE_SCHEMA=BINARY ? AND BINARY c.TABLE_NAME=BINARY ? ORDER BY c.ORDINAL_POSITION LIMIT 257`, schema, table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var c TableColumn
		var nullable string
		var key bool
		if err = rows.Scan(&c.Name, &c.DataType, &nullable, &c.Extra, &c.Definition, &c.Collation, &key); err != nil {
			return nil, err
		}
		if len(m.Columns) >= MaxColumns {
			return nil, errResultLimit
		}
		c.Nullable = nullable == "YES"
		upper := strings.ToUpper(c.Extra)
		c.Generated = strings.Contains(upper, "VIRTUAL GENERATED") || strings.Contains(upper, "STORED GENERATED") || strings.Contains(upper, "PERSISTENT GENERATED")
		c.Insertable = !c.Generated && mysqlInsertType(c.DataType) != ""
		m.Columns = append(m.Columns, c)
		if key {
			m.PrimaryKey = append(m.PrimaryKey, c.Name)
		}
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	classifyTable(m, kind)
	m.InsertCandidate = m.EditCandidate
	m.DeleteCandidate = m.EditCandidate
	return m, nil
}

func classifyTable(m *TableMetadata, kind string) {
	switch {
	case kind != "BASE TABLE":
		m.ReadOnlyReason = "Views are read-only."
	case !strings.EqualFold(m.Engine, "InnoDB"):
		m.ReadOnlyReason = "Queued editing initially requires an InnoDB table."
	case len(m.PrimaryKey) == 0:
		m.ReadOnlyReason = "Queued editing initially requires a primary key."
	default:
		m.EditCandidate = true
	}
}

func inspectTable(ctx context.Context, tx *sql.Tx, target inspectionTarget) (*QueryResult, error) {
	table := target.qualifiedName()
	if err := lockTableDefinition(ctx, tx, table); err != nil {
		return nil, err
	}
	metadata, err := tableMetadata(ctx, tx, target.schema, target.table)
	if err != nil {
		return nil, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT COLUMN_NAME FROM information_schema.KEY_COLUMN_USAGE
		WHERE BINARY TABLE_SCHEMA=BINARY ? AND BINARY TABLE_NAME=BINARY ? AND CONSTRAINT_NAME='PRIMARY'
		ORDER BY ORDINAL_POSITION LIMIT 256`, target.schema, target.table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var keys []string
	for rows.Next() {
		var key string
		if err := rows.Scan(&key); err != nil {
			return nil, err
		}
		keys = append(keys, database.QuoteIdentifier(key))
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	text := "SELECT * FROM " + table
	if len(keys) > 0 {
		text += " ORDER BY " + strings.Join(keys, ",")
	}
	result, err := query(ctx, tx, text+" LIMIT 501")
	if err != nil {
		return nil, err
	}
	result.Table = metadata
	result.Notice = "Table preview · first 500 rows."
	if len(keys) == 0 {
		result.Notice += " No primary key: order may change."
	}
	return result, nil
}

func (t inspectionTarget) qualifiedName() string {
	return database.QuoteIdentifier(t.schema) + "." + database.QuoteIdentifier(t.table)
}

// Hold a metadata lock so the definition and row access refer to the same table.
func lockTableDefinition(ctx context.Context, tx *sql.Tx, table string) error {
	probe, err := tx.QueryContext(ctx, "SELECT 1 FROM "+table+" LIMIT 0")
	if err != nil {
		return err
	}
	return probe.Close()
}
