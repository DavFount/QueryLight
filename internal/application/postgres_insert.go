package application

import (
	"context"
	"database/sql"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func postgresInputType(oid uint32) string {
	switch oid {
	case pgtype.BoolOID:
		return "bool"
	case pgtype.NumericOID:
		return "numeric"
	case pgtype.DateOID:
		return "date"
	case pgtype.ByteaOID:
		return ""
	}
	return postgresKeyType(oid)
}

func insertPostgresRow(ctx context.Context, tx *sql.Tx, target inspectionTarget, table *TableMetadata, row InsertDraft) error {
	invalid := &applyFailure{failure("validation", "This table or field does not support the requested insert.")}
	if !table.InsertCandidate {
		return invalid
	}
	columns := make(map[string]TableColumn, len(table.Columns))
	for _, column := range table.Columns {
		columns[column.Name] = column
	}
	names, params, matches := []string{}, []string{}, []string{}
	args := []any{}
	for _, value := range row.Values {
		column, exists := columns[value.Column]
		if !exists || !column.Insertable {
			return invalid
		}
		delete(columns, value.Column)
		typ := postgresInputType(column.postgresOID)
		if typ == "" || strings.ContainsRune(value.Text, 0) {
			return invalid
		}
		switch {
		case value.Mode == "value":
			args = append(args, value.Text)
		case value.Mode == "null" && column.Nullable && value.Text == "":
			args = append(args, nil)
		default:
			return invalid
		}
		name := pgx.Identifier{column.Name}.Sanitize()
		param := "($" + strconv.Itoa(len(args)) + "::pg_catalog.text)::pg_catalog." + typ
		names = append(names, name)
		params = append(params, param)
		if typ == "text" {
			name, param = postgresTextBytes(name), postgresTextBytes(param)
		}
		matches = append(matches, name+" IS NOT DISTINCT FROM "+param)
	}
	statement := "INSERT INTO " + pgx.Identifier{target.schema, target.table}.Sanitize()
	if len(names) == 0 {
		statement += " DEFAULT VALUES"
	} else {
		statement += " (" + strings.Join(names, ", ") + ") VALUES (" + strings.Join(params, ", ") + ") RETURNING " + strings.Join(matches, " AND ")
		var stored bool
		if err := tx.QueryRowContext(ctx, statement, args...).Scan(&stored); err != nil && err != sql.ErrNoRows {
			return err
		}
		if !stored {
			return &applyFailure{failure("value_changed", "PostgreSQL did not store the insert values exactly. The draft transaction was rolled back.")}
		}
		return nil
	}
	result, err := tx.ExecContext(ctx, statement, args...)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if count != 1 {
		return &applyFailure{failure("value_changed", "PostgreSQL did not insert the requested row. The batch was rolled back.")}
	}
	return nil
}
