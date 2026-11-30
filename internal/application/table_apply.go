package application

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	values "querylight/internal/database"
)

const maxDraftChanges = 256
const maxDraftBytes = 1024 * 1024

type inspectionTarget struct {
	schema string
	table  string
}

type applyFailure struct{ failure *Failure }

func (e *applyFailure) Error() string { return e.failure.Message }

type rowUpdate struct {
	position int
	where    string
	keyArgs  []any
	keys     []valueCheck
	edits    []columnUpdate
}

type valueCheck struct {
	expression string
	value      any
}

type columnUpdate struct {
	column   string
	original valueCheck
	next     valueCheck
}

func (s *Service) StartApply(req ApplyRequest) ActionReply {
	maxInserts := 32
	if len(req.csvLines) > 0 {
		maxInserts = maxCSVRows
	}
	if len(req.Changes)+len(req.Inserts)+len(req.Deletes) == 0 || len(req.Deletes) > maxDraftChanges || len(req.Changes) > maxDraftChanges || len(req.Inserts) > maxInserts {
		return ActionReply{Error: failure("validation", fmt.Sprintf("Apply supports up to 256 changed cells and %d new rows.", maxInserts))}
	}
	total := 0
	for _, change := range req.Changes {
		if len(change.Text) > values.MaxCellBytes || !utf8.ValidString(change.Text) || (change.Null && change.Text != "") {
			return ActionReply{Error: failure("validation", "Draft values must be valid UTF-8 within the 256 KiB cell limit.")}
		}
		total += len(change.Text)
		if total > maxDraftBytes {
			return ActionReply{Error: failure("limit", "Draft batches are limited to 1 MiB.")}
		}
	}
	for _, row := range req.Inserts {
		if len(row.Values) > MaxColumns {
			return ActionReply{Error: failure("limit", "An insert may contain up to 256 fields.")}
		}
		for _, value := range row.Values {
			if len(value.Text) > values.MaxCellBytes || !utf8.ValidString(value.Text) || !validPreviewColumn(value.Column) {
				return ActionReply{Error: failure("validation", "Insert fields must use valid UTF-8 and fit within the cell limit.")}
			}
			total += len(value.Text)
			if total > maxDraftBytes {
				return ActionReply{Error: failure("limit", "Draft batches are limited to 1 MiB.")}
			}
		}
	}
	encoded, err := json.Marshal(req)
	if err != nil || len(encoded) > maxDraftBytes {
		return ActionReply{Error: failure("limit", "Draft batches are limited to 1 MiB.")}
	}

	s.mu.Lock()
	preview := s.operations[req.InspectionID]
	if preview == nil || preview.inspection == nil || preview.view.Status != "succeeded" || preview.view.Result == nil {
		s.mu.Unlock()
		return ActionReply{Error: failure("preview", "Refresh the table before applying drafts.")}
	}
	if preview.applyLocked {
		s.mu.Unlock()
		return ActionReply{Error: failure("preview", "This preview already has an apply in progress or needs reconciliation.")}
	}
	c := s.connections[preview.connectionID]
	if c == nil {
		s.mu.Unlock()
		return ActionReply{Error: failure("disconnected", "Connect again.")}
	}

	target, snapshot := *preview.inspection, preview.view.Result
	o, ctx, fail := s.register(c, "")
	if fail != nil {
		s.mu.Unlock()
		return ActionReply{Error: fail}
	}
	preview.applyLocked = true
	s.mu.Unlock()

	go func() {
		start := time.Now()
		var result *QueryResult
		var err error
		if c.info.Engine == enginePostgres {
			result, err = applyPostgresDrafts(ctx, c.db, target, snapshot, req)
		} else {
			result, err = applyDrafts(ctx, c.db, target, snapshot, req)
		}
		var unknown *applyFailure
		if err != nil && (!errors.As(err, &unknown) || !unknown.failure.OutcomeUnknown) {
			s.mu.Lock()
			preview.applyLocked = false
			s.mu.Unlock()
		}
		if result != nil {
			result.ElapsedMS = time.Since(start).Milliseconds()
		}
		s.finish(o, nil, result, err, ctx)
	}()
	return ActionReply{ID: o.view.ID}
}

func applyDrafts(ctx context.Context, db *sql.DB, target inspectionTarget, snapshot *QueryResult, req ApplyRequest) (*QueryResult, error) {
	var batch []rowUpdate
	if len(req.Changes) > 0 {
		var err error
		batch, err = prepareUpdates(snapshot, req.Changes)
		if err != nil {
			return nil, err
		}
	}
	deleted := make(map[int]bool, len(req.Deletes))
	for _, position := range req.Deletes {
		if deleted[position] {
			return nil, &applyFailure{failure("validation", "A row can only be deleted once per batch.")}
		}
		deleted[position] = true
	}
	for _, row := range batch {
		if deleted[row.position] {
			return nil, &applyFailure{failure("validation", "A row cannot be updated and deleted in the same batch.")}
		}
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	table := target.qualifiedName()
	if err := lockTableDefinition(ctx, tx, table); err != nil {
		return nil, err
	}
	current, err := tableMetadata(ctx, tx, target.schema, target.table)
	if err != nil {
		return nil, err
	}
	if !current.EditCandidate || !reflect.DeepEqual(current, snapshot.Table) {
		return nil, &applyFailure{failure("schema_changed", "The table definition changed. Review your drafts and refresh the table before applying again.")}
	}

	for _, row := range batch {
		if err = matchRow(ctx, tx, table, row, false); err != nil {
			return nil, err
		}
	}
	for _, row := range batch {
		assignments := make([]string, 0, len(row.edits))
		args := make([]any, 0, len(row.edits)+len(row.keyArgs))
		for _, edit := range row.edits {
			assignments = append(assignments, edit.column+"=?")
			args = append(args, edit.next.value)
		}
		args = append(args, row.keyArgs...)
		if _, err = tx.ExecContext(ctx, "UPDATE "+table+" SET "+strings.Join(assignments, ",")+" WHERE "+row.where, args...); err != nil {
			return nil, err
		}
	}
	for _, position := range req.Deletes {
		if err := deleteMySQLRow(ctx, tx, table, snapshot, position); err != nil {
			return nil, err
		}
	}
	for index, row := range req.Inserts {
		if err := insertMySQLRow(ctx, tx, table, current, row); err != nil {
			return nil, csvApplyError(req, index, err)
		}
	}
	for _, row := range batch {
		if err = matchRow(ctx, tx, table, row, true); err != nil {
			return nil, err
		}
	}
	if err = ctx.Err(); err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, unknownDraftCommit()
	}
	return &QueryResult{AffectedRows: strconv.Itoa(len(batch) + len(req.Inserts) + len(req.Deletes))}, nil
}

func unknownDraftCommit() error {
	f := failure("commit_unknown", "Commit could not be confirmed. Drafts are retained. Inspect the server before making further changes.")
	f.OutcomeUnknown = true
	return &applyFailure{f}
}

func matchRow(ctx context.Context, tx *sql.Tx, table string, row rowUpdate, after bool) error {
	checks := append([]valueCheck{}, row.keys...)
	for _, edit := range row.edits {
		check := edit.original
		if after {
			check = edit.next
		}
		checks = append(checks, check)
	}
	expressions := make([]string, 0, len(checks))
	args := make([]any, 0, len(checks)+len(row.keyArgs))
	for _, check := range checks {
		expressions = append(expressions, check.expression+" <=> CAST(? AS BINARY)")
		args = append(args, check.value)
	}
	args = append(args, row.keyArgs...)
	var matches bool
	err := tx.QueryRowContext(ctx, "SELECT "+strings.Join(expressions, " AND ")+" FROM "+table+" WHERE "+row.where+" FOR UPDATE", args...).Scan(&matches)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if matches {
		return nil
	}
	return draftRowMismatch(row.position, after)
}

func draftRowMismatch(position int, after bool) error {
	if after {
		return &applyFailure{failure("value_changed", fmt.Sprintf("Preview row %d did not store the requested values exactly. The draft transaction was rolled back.", position+1))}
	}
	return &applyFailure{failure("conflict", fmt.Sprintf("Preview row %d was removed or changed on the server. Review your drafts and inspect the current values.", position+1))}
}

func prepareUpdates(snapshot *QueryResult, changes []DraftChange) ([]rowUpdate, error) {
	return prepareDraftUpdates(snapshot, changes, func(name string, cell Cell, _ int) (string, any, valueCheck, bool) {
		return primaryKeyBinding(name, cell)
	}, func(name string) (string, string) {
		identifier := values.QuoteIdentifier(name)
		return identifier, mysqlColumnBytes(name)
	})
}

func prepareDraftUpdates(
	snapshot *QueryResult,
	changes []DraftChange,
	bindKey func(string, Cell, int) (string, any, valueCheck, bool),
	bindText func(string) (string, string),
) ([]rowUpdate, error) {
	invalid := &applyFailure{failure("validation", "The batch contains a duplicate or unsupported change.")}
	if snapshot.Table == nil || !snapshot.Table.EditCandidate || len(snapshot.Table.PrimaryKey) == 0 {
		return nil, invalid
	}
	columns := make(map[string]TableColumn, len(snapshot.Table.Columns))
	for _, col := range snapshot.Table.Columns {
		columns[col.Name] = col
	}
	indices := make(map[string]int, len(snapshot.Columns))
	for index, col := range snapshot.Columns {
		indices[col.Name] = index
	}
	keys := make(map[string]bool, len(snapshot.Table.PrimaryKey))
	for _, key := range snapshot.Table.PrimaryKey {
		keys[key] = true
	}
	rows := make(map[int]*rowUpdate)
	seen := make(map[[2]int]bool)
	for _, change := range changes {
		if change.Row < 0 || change.Row >= len(snapshot.Rows) || change.Column < 0 || change.Column >= len(snapshot.Columns) {
			return nil, invalid
		}
		cells := snapshot.Rows[change.Row]
		name := snapshot.Columns[change.Column].Name
		column, ok := columns[name]
		original := cells[change.Column]
		position := [2]int{change.Row, change.Column}
		if !ok || keys[name] || column.Generated || column.ReadOnly || !draftValueSupported(snapshot.Table, column, original) ||
			(change.Null && !column.Nullable) || seen[position] {
			return nil, invalid
		}
		seen[position] = true
		row := rows[change.Row]
		if row == nil {
			row = &rowUpdate{position: change.Row}
			predicates := make([]string, 0, len(keys))
			for _, key := range snapshot.Table.PrimaryKey {
				index, exists := indices[key]
				if !exists {
					return nil, invalid
				}
				predicate, arg, check, supported := bindKey(key, cells[index], len(row.keyArgs)+1)
				if !supported {
					return nil, &applyFailure{failure("validation", "A complete integer, text, or binary primary key is required.")}
				}
				predicates = append(predicates, predicate)
				row.keyArgs = append(row.keyArgs, arg)
				row.keys = append(row.keys, check)
			}
			row.where = strings.Join(predicates, " AND ")
			rows[change.Row] = row
		}
		identifier, expression := bindText(name)
		var oldValue, newValue any
		if original.Kind != "null" {
			oldValue = original.Value
		}
		if !change.Null {
			newValue = change.Text
		}
		row.edits = append(row.edits, columnUpdate{identifier, valueCheck{expression, oldValue}, valueCheck{expression, newValue}})
	}
	batch := make([]rowUpdate, 0, len(rows))
	for _, row := range rows {
		batch = append(batch, *row)
	}
	sort.Slice(batch, func(i, j int) bool { return batch[i].position < batch[j].position })
	return batch, nil
}

func writableText(dataType string) bool {
	switch dataType {
	case "char", "varchar", "tinytext", "text", "mediumtext", "longtext":
		return true
	}
	return false
}

func primaryKeyBinding(name string, cell Cell) (string, any, valueCheck, bool) {
	if cell.Unavailable {
		return "", nil, valueCheck{}, false
	}
	col := values.QuoteIdentifier(name)
	switch cell.Kind {
	case "integer":
		// Casting prevents MySQL from comparing a string and BIGINT as doubles.
		return col + "=CAST(? AS DECIMAL(65,0))", cell.Value, valueCheck{"CAST(" + col + " AS BINARY)", cell.Value}, true
	case "text":
		return col + "=?", cell.Value, valueCheck{"CAST(CONVERT(" + col + " USING utf8mb4) AS BINARY)", cell.Value}, true
	case "binary":
		raw, err := base64.StdEncoding.DecodeString(cell.Value)
		return col + "=?", raw, valueCheck{"CAST(" + col + " AS BINARY)", raw}, err == nil
	}
	return "", nil, valueCheck{}, false
}

func draftValueSupported(table *TableMetadata, column TableColumn, original Cell) bool {
	if original.Unavailable {
		return false
	}
	if table.Engine != "PostgreSQL" {
		switch original.Kind {
		case "text", "integer", "decimal", "temporal", "null":
			return mysqlInsertType(column.DataType) != ""
		default:
			return false
		}
	}
	return postgresInputType(column.postgresOID) != ""
}
