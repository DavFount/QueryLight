package application

import (
	"context"
	"database/sql"
	"encoding/base64"
	"strings"

	values "querylight/internal/database"
)

func deleteMySQLRow(ctx context.Context, tx *sql.Tx, relation string, snapshot *QueryResult, position int) error {
	invalid := &applyFailure{failure("validation", "Deleting a row requires an eligible table and complete original values.")}
	if !snapshot.Table.DeleteCandidate || position < 0 || position >= len(snapshot.Rows) {
		return invalid
	}
	keys := make(map[string]bool, len(snapshot.Table.PrimaryKey))
	for _, key := range snapshot.Table.PrimaryKey {
		keys[key] = true
	}
	predicates, comparisons := []string{}, []string{}
	args, checks := []any{}, []any{}
	for index, field := range snapshot.Columns {
		cell := snapshot.Rows[position][index]
		if cell.Unavailable || cell.Kind == "unsupported" {
			return invalid
		}
		if keys[field.Name] {
			predicate, arg, _, ok := primaryKeyBinding(field.Name, cell)
			if !ok {
				return invalid
			}
			predicates = append(predicates, predicate)
			args = append(args, arg)
		}
		expression := mysqlColumnBytes(field.Name)
		var original any
		switch cell.Kind {
		case "null":
		case "binary":
			raw, err := base64.StdEncoding.DecodeString(cell.Value)
			if err != nil {
				return invalid
			}
			expression, original = "CAST("+values.QuoteIdentifier(field.Name)+" AS BINARY)", raw
		default:
			original = cell.Value
		}
		comparisons = append(comparisons, expression+" <=> CAST(? AS BINARY)")
		checks = append(checks, original)
	}
	if len(predicates) != len(keys) || len(keys) == 0 {
		return invalid
	}
	result, err := tx.ExecContext(ctx, "DELETE FROM "+relation+" WHERE "+strings.Join(append(predicates, comparisons...), " AND "), append(args, checks...)...)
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
