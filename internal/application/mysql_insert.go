package application

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	values "querylight/internal/database"
)

func mysqlInsertType(dataType string) string {
	switch strings.ToLower(dataType) {
	case "tinyint", "smallint", "mediumint", "int", "integer", "bigint":
		return "integer"
	case "decimal", "numeric", "date", "datetime", "timestamp", "time", "year":
		return "scalar"
	}
	if writableText(dataType) {
		return "text"
	}
	return ""
}

func mysqlColumnBytes(column string) string {
	name := values.QuoteIdentifier(column)
	return "CAST(CONVERT(" + name + " USING utf8mb4) AS BINARY)"
}

func insertMySQLRow(ctx context.Context, tx *sql.Tx, table string, metadata *TableMetadata, row InsertDraft) error {
	invalid := &applyFailure{failure("validation", "This table or field does not support the requested insert.")}
	if !metadata.InsertCandidate {
		return invalid
	}
	columns := make(map[string]TableColumn, len(metadata.Columns))
	for _, column := range metadata.Columns {
		columns[column.Name] = column
	}
	supplied := make(map[string]string, len(row.Values))
	names, params, matches := []string{}, []string{}, []string{}
	args := []any{}
	for _, value := range row.Values {
		column, exists := columns[value.Column]
		_, duplicate := supplied[value.Column]
		if !exists || duplicate || !column.Insertable || strings.ContainsRune(value.Text, 0) {
			return invalid
		}
		supplied[value.Column] = value.Text
		switch {
		case value.Mode == "value":
			args = append(args, value.Text)
		case value.Mode == "null" && column.Nullable && value.Text == "":
			args = append(args, nil)
		default:
			return invalid
		}
		names = append(names, values.QuoteIdentifier(column.Name))
		params = append(params, "?")
		matches = append(matches, mysqlColumnBytes(column.Name)+" <=> CAST(? AS BINARY)")
	}
	predicates, keyArgs := []string{}, []any{}
	if len(args) != 0 {
		for _, name := range metadata.PrimaryKey {
			column := columns[name]
			quoted := values.QuoteIdentifier(name)
			if text, ok := supplied[name]; ok {
				predicate := quoted + "=?"
				if mysqlInsertType(column.DataType) == "integer" {
					predicate = quoted + "=CAST(? AS DECIMAL(65,0))"
				}
				predicates = append(predicates, predicate)
				keyArgs = append(keyArgs, text)
			} else if strings.Contains(strings.ToLower(column.Extra), "auto_increment") {
				predicates = append(predicates, quoted+"=LAST_INSERT_ID()")
			} else {
				return &applyFailure{failure("validation", "Enter each primary-key value or use an auto-increment key to verify the new row.")}
			}
		}
	}
	result, err := tx.ExecContext(ctx, "INSERT INTO "+table+" ("+strings.Join(names, ", ")+") VALUES ("+strings.Join(params, ", ")+")", args...)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return err
	}
	mismatch := &applyFailure{failure("value_changed", "The server did not store the insert values exactly. The draft transaction was rolled back.")}
	if count != 1 {
		return mismatch
	}
	if len(matches) == 0 {
		return nil
	}
	var stored bool
	err = tx.QueryRowContext(ctx, "SELECT "+strings.Join(matches, " AND ")+" FROM "+table+" WHERE "+strings.Join(predicates, " AND ")+" FOR UPDATE", append(args, keyArgs...)...).Scan(&stored)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if !stored {
		return mismatch
	}
	return nil
}
