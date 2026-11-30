package application

import (
	"context"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"reflect"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
)

func postgresTableMetadata(ctx context.Context, tx *sql.Tx, schema, table string) (*TableMetadata, error) {
	meta := &TableMetadata{Engine: "PostgreSQL", PrimaryKey: []string{}, Columns: []TableColumn{}}
	var standard bool
	const relation = `SELECT c.oid,
		pg_catalog.has_table_privilege(c.oid, 'INSERT'), pg_catalog.has_table_privilege(c.oid, 'DELETE'), c.relkind='r' AND NOT c.relispartition AND NOT c.relhasrules
		AND NOT EXISTS (SELECT 1 FROM pg_catalog.pg_inherits WHERE inhparent=c.oid)
		FROM pg_catalog.pg_class c JOIN pg_catalog.pg_namespace n ON n.oid=c.relnamespace
		WHERE n.nspname=$1 AND c.relname=$2`
	if err := tx.QueryRowContext(ctx, relation, schema, table).Scan(&meta.postgresOID, &meta.InsertCandidate, &meta.DeleteCandidate, &standard); err != nil {
		return nil, err
	}
	const columns = `SELECT a.attname, t.typname, a.atttypid, a.atttypmod, a.attcollation::text,
		NOT a.attnotnull, a.attgenerated<>'', NOT pg_catalog.has_column_privilege(a.attrelid,a.attnum,'UPDATE'),
        a.attidentity <> 'a' AND a.attgenerated = '' AND pg_catalog.has_column_privilege(a.attrelid,a.attnum,'INSERT'),
		COALESCE((SELECT k.position FROM pg_catalog.pg_index i
			CROSS JOIN LATERAL unnest(i.indkey) WITH ORDINALITY AS k(attnum, position)
			WHERE i.indrelid=a.attrelid AND i.indisprimary AND i.indisvalid
			  AND k.position <= i.indnkeyatts AND k.attnum=a.attnum), 0)
		FROM pg_catalog.pg_attribute a JOIN pg_catalog.pg_type t ON t.oid=a.atttypid
		WHERE a.attrelid=$1 AND a.attnum>0 AND NOT a.attisdropped ORDER BY a.attnum LIMIT 257`
	rows, err := tx.QueryContext(ctx, columns, meta.postgresOID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	keys := map[int]TableColumn{}
	writable := false
	for rows.Next() {
		var column TableColumn
		var keyPosition int
		if err := rows.Scan(&column.Name, &column.DataType, &column.postgresOID, &column.postgresTypeMod,
			&column.Collation, &column.Nullable, &column.Generated, &column.ReadOnly, &column.Insertable, &keyPosition); err != nil {
			return nil, err
		}
		if len(meta.Columns) >= MaxColumns {
			return nil, errResultLimit
		}
		// Fixed-width, domain and extension text types may coerce values.
		column.ReadOnly = column.ReadOnly || postgresInputType(column.postgresOID) == ""
		column.Insertable = column.Insertable && postgresInputType(column.postgresOID) != ""
		meta.Columns = append(meta.Columns, column)
		if keyPosition != 0 {
			keys[keyPosition] = column
		} else if !column.Generated && !column.ReadOnly {
			writable = true
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	supportedKey := len(keys) > 0
	for position := 1; position <= len(keys); position++ {
		key, exists := keys[position]
		if !exists {
			return nil, errors.New("PostgreSQL returned invalid primary-key metadata")
		}
		meta.PrimaryKey = append(meta.PrimaryKey, key.Name)
		supportedKey = supportedKey && postgresKeyType(key.postgresOID) != ""
	}
	meta.InsertCandidate = meta.InsertCandidate && standard
	meta.DeleteCandidate = meta.DeleteCandidate && standard && supportedKey
	switch {
	case !standard:
		meta.ReadOnlyReason = "PostgreSQL editing requires an ordinary table without inheritance or rewrite rules."
	case len(keys) == 0:
		meta.ReadOnlyReason = "PostgreSQL editing requires a primary key."
	case !supportedKey:
		meta.ReadOnlyReason = "This PostgreSQL primary-key type is read-only."
	case !writable:
		meta.ReadOnlyReason = "No supported updatable PostgreSQL columns."
	default:
		meta.EditCandidate = true
	}
	return meta, nil
}

func postgresKeyType(oid uint32) string {
	switch oid {
	case pgtype.Int2OID:
		return "int2"
	case pgtype.Int4OID:
		return "int4"
	case pgtype.Int8OID:
		return "int8"
	case pgtype.TextOID, pgtype.VarcharOID:
		return "text"
	case pgtype.UUIDOID:
		return "uuid"
	case pgtype.ByteaOID:
		return "bytea"
	default:
		return ""
	}
}

func applyPostgresDrafts(ctx context.Context, db *sql.DB, target inspectionTarget, snapshot *QueryResult, request ApplyRequest) (*QueryResult, error) {
	if snapshot.Table == nil {
		return nil, &applyFailure{failure("validation", "Refresh the table before applying drafts.")}
	}
	keyTypes := make(map[string]uint32, len(snapshot.Table.Columns))
	for _, column := range snapshot.Table.Columns {
		keyTypes[column.Name] = column.postgresOID
	}
	var batch []rowUpdate
	var err error
	if len(request.Changes) > 0 {
		batch, err = prepareDraftUpdates(snapshot, request.Changes, func(name string, cell Cell, index int) (string, any, valueCheck, bool) {
			return postgresPrimaryKey(name, keyTypes[name], cell, index)
		}, func(name string) (string, string) {
			column := pgx.Identifier{name}.Sanitize()
			return column, postgresColumnBytes(column, keyTypes[name])
		})
		if err != nil {
			return nil, err
		}
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	relation := "ONLY " + pgx.Identifier{target.schema, target.table}.Sanitize()
	if err := lockTableDefinition(ctx, tx, relation); err != nil {
		return nil, err
	}
	current, err := postgresTableMetadata(ctx, tx, target.schema, target.table)
	if err != nil {
		return nil, err
	}
	if !reflect.DeepEqual(current, snapshot.Table) {
		return nil, &applyFailure{failure("schema_changed", "The table definition or permissions changed. Review your drafts and refresh the table before applying again.")}
	}
	deleted := make(map[int]bool, len(request.Deletes))
	for _, position := range request.Deletes {
		if deleted[position] {
			return nil, &applyFailure{failure("validation", "A row can only be deleted once per batch.")}
		}
		deleted[position] = true
	}
	quotedTypes := make(map[string]string, len(current.Columns))
	for _, column := range current.Columns {
		quotedTypes[pgx.Identifier{column.Name}.Sanitize()] = postgresInputType(column.postgresOID)
	}
	for _, row := range batch {
		if deleted[row.position] {
			return nil, &applyFailure{failure("validation", "A row cannot be updated and deleted in the same batch.")}
		}
		if err := matchPostgresDraftRow(ctx, tx, relation, row, false); err != nil {
			return nil, err
		}
	}
	for _, row := range batch {
		keys, args := postgresDraftChecks(append([]any{}, row.keyArgs...), row.keys)
		assignments := make([]string, 0, len(row.edits))
		for _, edit := range row.edits {
			args = append(args, edit.next.value)
			assignments = append(assignments, edit.column+"=($"+strconv.Itoa(len(args))+"::pg_catalog.text)::pg_catalog."+quotedTypes[edit.column])
		}
		result, err := tx.ExecContext(ctx, "UPDATE "+relation+" SET "+strings.Join(assignments, ", ")+" WHERE "+row.where+" AND "+strings.Join(keys, " AND "), args...)
		if err != nil {
			return nil, err
		}
		affected, err := result.RowsAffected()
		if err != nil {
			return nil, err
		}
		if affected != 1 {
			return nil, draftRowMismatch(row.position, true)
		}
	}
	for _, position := range request.Deletes {
		if err := deletePostgresRow(ctx, tx, relation, snapshot, position); err != nil {
			return nil, err
		}
	}
	for index, row := range request.Inserts {
		if err := insertPostgresRow(ctx, tx, target, current, row); err != nil {
			return nil, csvApplyError(request, index, err)
		}
	}
	// Check deferred constraints and fire queued constraint triggers before
	// verifying the final row values.
	if _, err := tx.ExecContext(ctx, "SET CONSTRAINTS ALL IMMEDIATE"); err != nil {
		return nil, err
	}
	for _, row := range batch {
		if err := matchPostgresDraftRow(ctx, tx, relation, row, true); err != nil {
			return nil, err
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		var pg *pgconn.PgError
		if errors.As(err, &pg) && (strings.HasPrefix(pg.Code, "23") || pg.Code == "40001" || pg.Code == "40P01") {
			return nil, err
		}
		return nil, unknownDraftCommit()
	}
	return &QueryResult{AffectedRows: strconv.Itoa(len(batch) + len(request.Inserts) + len(request.Deletes))}, nil
}

func postgresPrimaryKey(name string, oid uint32, cell Cell, index int) (string, any, valueCheck, bool) {
	typ := postgresKeyType(oid)
	if cell.Unavailable || typ == "" {
		return "", nil, valueCheck{}, false
	}
	column := pgx.Identifier{name}.Sanitize()
	param := "$" + strconv.Itoa(index)
	switch {
	case oid == pgtype.ByteaOID && cell.Kind == "binary":
		raw, err := base64.StdEncoding.DecodeString(cell.Value)
		return column + "=" + param + "::pg_catalog.bytea", raw, valueCheck{column, raw}, err == nil
	case cell.Kind == "integer" && (oid == pgtype.Int2OID || oid == pgtype.Int4OID || oid == pgtype.Int8OID),
		cell.Kind == "text" && (oid == pgtype.TextOID || oid == pgtype.VarcharOID || oid == pgtype.UUIDOID):
		cast := param + "::pg_catalog.text"
		if typ != "text" {
			cast = "(" + cast + ")::pg_catalog." + typ
		}
		return column + "=" + cast, cell.Value, valueCheck{postgresTextBytes(column), cell.Value}, true
	default:
		return "", nil, valueCheck{}, false
	}
}

func postgresTextBytes(column string) string {
	return "pg_catalog.convert_to(" + column + "::pg_catalog.text, 'UTF8')"
}

func matchPostgresDraftRow(ctx context.Context, tx *sql.Tx, table string, row rowUpdate, after bool) error {
	keys, args := postgresDraftChecks(append([]any{}, row.keyArgs...), row.keys)
	checks := make([]valueCheck, 0, len(row.edits))
	for _, edit := range row.edits {
		check := edit.original
		if after {
			check = edit.next
		}
		checks = append(checks, check)
	}
	expressions, args := postgresDraftChecks(args, checks)
	var matches bool
	err := tx.QueryRowContext(ctx, fmt.Sprintf("SELECT %s FROM %s WHERE %s AND %s FOR UPDATE",
		strings.Join(expressions, " AND "), table, row.where, strings.Join(keys, " AND ")), args...).Scan(&matches)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if !matches {
		return draftRowMismatch(row.position, after)
	}
	return nil
}

func postgresDraftChecks(args []any, checks []valueCheck) ([]string, []any) {
	expressions := make([]string, 0, len(checks))
	for _, check := range checks {
		value := check.value
		if text, ok := value.(string); ok {
			value = []byte(text)
		}
		args = append(args, value)
		expressions = append(expressions, check.expression+" IS NOT DISTINCT FROM $"+strconv.Itoa(len(args))+"::pg_catalog.bytea")
	}
	return expressions, args
}

func postgresColumnBytes(column string, oid uint32) string {
	if oid == pgtype.BoolOID {
		return postgresTextBytes("pg_catalog.boolout(" + column + ")")
	}
	return postgresTextBytes(column)
}
