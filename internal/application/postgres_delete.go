package application

import (
	"context"
	"database/sql"
	"encoding/base64"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func deletePostgresRow(ctx context.Context, tx *sql.Tx, relation string, snapshot *QueryResult, position int) error {
	invalid := &applyFailure{failure("validation", "Deleting a row requires an eligible table and complete original values.")}
	if !snapshot.Table.DeleteCandidate || position < 0 || position >= len(snapshot.Rows) {
		return invalid
	}
	columns := make(map[string]TableColumn, len(snapshot.Table.Columns))
	for _, column := range snapshot.Table.Columns {
		columns[column.Name] = column
	}
	keys := make(map[string]bool, len(snapshot.Table.PrimaryKey))
	for _, name := range snapshot.Table.PrimaryKey {
		keys[name] = true
	}
	var predicates []string
	var args []any
	var checks []valueCheck
	for index, field := range snapshot.Columns {
		cell := snapshot.Rows[position][index]
		column, found := columns[field.Name]
		if cell.Unavailable || !found || cell.Kind == "unsupported" {
			return invalid
		}
		if keys[field.Name] {
			predicate, arg, _, valid := postgresPrimaryKey(field.Name, column.postgresOID, cell, len(args)+1)
			if !valid {
				return invalid
			}
			predicates = append(predicates, predicate)
			args = append(args, arg)
		}
		name := pgx.Identifier{field.Name}.Sanitize()
		expression := postgresColumnBytes(name, column.postgresOID)
		var value any
		switch {
		case cell.Kind == "null":
			if column.postgresOID == pgtype.ByteaOID {
				expression = name
			}
		case column.postgresOID == pgtype.ByteaOID:
			raw, err := base64.StdEncoding.DecodeString(cell.Value)
			if err != nil {
				return invalid
			}
			expression, value = name, raw
		default:
			value = cell.Value
		}
		checks = append(checks, valueCheck{expression, value})
	}
	if len(predicates) != len(keys) {
		return invalid
	}
	comparisons, args := postgresDraftChecks(args, checks)
	predicates = append(predicates, comparisons...)
	result, err := tx.ExecContext(ctx, "DELETE FROM "+relation+" WHERE "+strings.Join(predicates, " AND "), args...)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if count != 1 {
		return draftRowMismatch(position, false)
	}
	return nil
}
