//go:build integration

package application

import (
	"context"
	"os"
	"strconv"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func TestLivePostgreSQLCreationAndTransactions(t *testing.T) {
	ctx := context.Background()
	port := 15432
	if setting := os.Getenv("QUERYLIGHT_POSTGRES_PORT"); setting != "" {
		value, err := strconv.Atoi(setting)
		if err != nil {
			t.Fatal(err)
		}
		port = value
	}
	service := NewService(ctx)
	defer service.Shutdown()
	reply := service.Connect(ConnectionConfig{Engine: enginePostgres, Host: "127.0.0.1", Port: port,
		User: "querylight", Password: "querylight-local-only", Database: "querylight_test"}, false)
	if reply.Error != nil {
		t.Fatal(reply.Error)
	}
	id := reply.Connection.ID
	db := service.connections[id].db
	finish := func(reply ActionReply, code string) OperationView {
		t.Helper()
		if reply.Error != nil {
			t.Fatal(reply.Error)
		}
		op := await(t, service, reply.ID)
		if (op.Error == nil && code != "") || (op.Error != nil && op.Error.Code != code) {
			t.Fatalf("wanted %q, got %+v", code, op.Error)
		}
		return op
	}
	schema, table := "editing_fixture", "flow_"+uuid.NewString()
	relation := pgx.Identifier{schema, table}.Sanitize()
	create := CreatePostgresRequest{ConnectionID: id, Schema: schema, Table: table, Columns: []CreateColumn{
		{Name: "id", Type: "bigint", PrimaryKey: true, DefaultMode: "identity"},
		{Name: "note", Type: "text", Nullable: true, DefaultMode: "value", DefaultValue: "It’s a \\ ' literal"},
		{Name: "counted", Type: "integer", Nullable: true},
		{Name: "flag", Type: "boolean", Nullable: true},
	}}
	created := finish(service.StartPostgresCreate(create), "")
	service.ReleaseOperation(created.ID)
	defer func() {
		if _, err := db.ExecContext(ctx, "DROP TABLE "+relation); err != nil {
			t.Error(err)
		}
	}()
	finish(service.StartPostgresCreate(CreatePostgresRequest{ConnectionID: id, Schema: "denied_" + uuid.NewString()}), "permission")
	inspect := func(schema, table string, offset, size int) OperationView {
		t.Helper()
		return finish(service.StartPostgresPreview(PostgresPreviewRequest{ConnectionID: id, Schema: schema, Table: table, Offset: offset, PageSize: size}), "")
	}
	preview := inspect(schema, table, 0, 0)
	if !preview.Result.Table.InsertCandidate || !preview.Result.Table.DeleteCandidate {
		t.Fatal("table owner should be able to insert and delete")
	}
	applied := finish(service.StartApply(ApplyRequest{InspectionID: preview.ID, Inserts: []InsertDraft{
		{Values: []InsertValue{{Column: "counted", Mode: "value", Text: "1"}, {Column: "flag", Mode: "value", Text: "true"}}},
		{Values: []InsertValue{{Column: "note", Mode: "null"}}},
		{Values: []InsertValue{{Column: "note", Mode: "value"}}},
	}}), "")
	if applied.Result.AffectedRows != "3" {
		t.Fatal(applied.Result)
	}
	service.ReleaseOperation(preview.ID)
	service.ReleaseOperation(applied.ID)

	preview = inspect(schema, table, 0, 0)
	rows := preview.Result.Rows
	if len(rows) != 3 || rows[0][1].Value != create.Columns[1].DefaultValue || rows[1][1].Kind != "null" || rows[2][1].Kind != "text" || rows[2][1].Value != "" {
		t.Fatalf("unexpected inserted values: %+v", rows)
	}
	finish(service.StartApply(ApplyRequest{InspectionID: preview.ID, Changes: []DraftChange{
		{Row: 0, Column: 2, Text: "42"}, {Row: 0, Column: 3, Text: "f"},
	}, Deletes: []int{1}}), "")
	service.ReleaseOperation(preview.ID)
	preview = inspect(schema, table, 0, 0)
	if len(preview.Result.Rows) != 2 || preview.Result.Rows[0][2].Value != "42" || preview.Result.Rows[0][3].Value != "f" {
		t.Fatalf("typed update or deletion failed: %+v", preview.Result.Rows)
	}

	if _, err := db.ExecContext(ctx, "UPDATE "+relation+" SET note = 'server change' WHERE id=1"); err != nil {
		t.Fatal(err)
	}
	finish(service.StartApply(ApplyRequest{InspectionID: preview.ID, Deletes: []int{0}}), "conflict")
	service.ReleaseOperation(preview.ID)
	first := inspect("public", "grid_rows", 0, 100)
	second := inspect("public", "grid_rows", first.Result.NextOffset, 100)
	if first.Result.NextOffset != 100 || len(first.Result.Rows) != 100 || second.Result.Rows[0][0].Value != "101" {
		t.Fatalf("unexpected pagination: first next %d, second first %s", first.Result.NextOffset, second.Result.Rows[0][0].Value)
	}
	service.ReleaseOperation(first.ID)
	service.ReleaseOperation(second.ID)
	editor := service.OpenEditor(id, schema)
	if editor.Error != nil {
		t.Fatal(editor.Error)
	}
	run := func(req ExecutionRequest, state, code string) {
		t.Helper()
		req.EditorID = editor.ID
		op := finish(service.StartExecution(req), code)
		service.ReleaseOperation(op.ID)
		if op.TransactionState != state {
			t.Fatalf("expected transaction %s, got %s", state, op.TransactionState)
		}
	}
	run(ExecutionRequest{Transaction: "begin"}, "open", "")
	run(ExecutionRequest{Mode: "statement", SQL: "DELETE FROM " + relation}, "open", "")
	run(ExecutionRequest{Transaction: "rollback"}, "idle", "")
	run(ExecutionRequest{Transaction: "begin"}, "open", "")
	run(ExecutionRequest{Mode: "rows", SQL: "SELECT 1/0"}, "failed", "database")
	run(ExecutionRequest{Transaction: "rollback"}, "idle", "")
	run(ExecutionRequest{Transaction: "begin"}, "open", "")
	run(ExecutionRequest{Mode: "statement", SQL: "UPDATE " + relation + " SET counted=54 WHERE id=1"}, "open", "")
	run(ExecutionRequest{Transaction: "commit"}, "idle", "")
	var count, stored int
	if err := db.QueryRowContext(ctx, "SELECT count(*), max(counted) FROM "+relation).Scan(&count, &stored); err != nil || count != 2 || stored != 54 {
		t.Fatalf("rollback or commit failed: %d/%d (%v)", count, stored, err)
	}
}
