//go:build integration

package application

import (
	"context"
	"database/sql"
	"os"
	"strconv"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func TestLivePostgreSQLApplyDrafts(t *testing.T) {
	port := 15432
	if input := os.Getenv("QUERYLIGHT_POSTGRES_PORT"); input != "" {
		var err error
		port, err = strconv.Atoi(input)
		if err != nil {
			t.Fatal(err)
		}
	}
	ctx := context.Background()
	cfg := ConnectionConfig{Engine: enginePostgres, Host: "127.0.0.1", Port: port,
		User: "querylight", Password: "querylight-local-only", Database: "querylight_test"}
	s := NewService(ctx)
	defer s.Shutdown()
	reply := s.Connect(cfg, false)
	if reply.Error != nil {
		t.Fatal(reply.Error)
	}
	t.Log("server", reply.Connection.Version)
	id := reply.Connection.ID
	c := s.connections[id]
	db := c.db

	inspection := func(req PostgresPreviewRequest) OperationView {
		t.Helper()
		req.ConnectionID = id
		start := s.StartPostgresPreview(req)
		if start.Error != nil {
			t.Fatal(start.Error)
		}
		op := await(t, s, start.ID)
		if op.Error != nil {
			t.Fatal(op.Error)
		}
		t.Cleanup(func() { s.ReleaseOperation(start.ID) })
		return op
	}
	sample := inspection(PostgresPreviewRequest{Schema: "public", Table: "editable_samples"})
	if !sample.Result.Table.EditCandidate || sample.Result.Table.Columns[0].ReadOnly == false ||
		sample.Result.Table.Columns[1].ReadOnly {
		t.Fatal("fixture column privileges were not reflected in edit eligibility")
	}
	if inspection(PostgresPreviewRequest{Schema: "public", Table: "ready_view"}).Result.Table.EditCandidate {
		t.Fatal("view was reported editable")
	}
	if inspection(PostgresPreviewRequest{Schema: "public", Table: "grid_rows"}).Result.Table.EditCandidate {
		t.Fatal("select-only table was reported editable")
	}

	schema, name := "editing_fixture", "apply_"+uuid.NewString()
	relation := pgx.Identifier{schema, name}.Sanitize()
	exec := func(statement string) {
		t.Helper()
		if _, err := db.ExecContext(ctx, statement); err != nil {
			t.Fatal(err)
		}
	}
	exec("CREATE TABLE " + relation + " (id bigint, token bytea, label varchar(24) UNIQUE, note text, summary text GENERATED ALWAYS AS (label || note) STORED, PRIMARY KEY (id, token))")
	defer func() {
		if _, err := db.ExecContext(ctx, "DROP TABLE "+relation); err != nil {
			t.Error(err)
		}
	}()
	exec("INSERT INTO " + relation + " VALUES (9223372036854775806,'\\x00ff','First',NULL),(9223372036854775807,'\\x00ff','Second','before')")

	apply := func(preview OperationView, changes ...DraftChange) OperationView {
		t.Helper()
		reply := s.StartApply(ApplyRequest{InspectionID: preview.ID, Changes: changes})
		if reply.Error != nil {
			t.Fatal(reply.Error)
		}
		defer s.ReleaseOperation(reply.ID)
		return await(t, s, reply.ID)
	}
	expectCode := func(op OperationView, code string) {
		t.Helper()
		if op.Error == nil || op.Error.Code != code || op.Error.OutcomeUnknown {
			t.Fatalf("want %s, got %+v", code, op.Error)
		}
	}
	labels := func(want string) {
		t.Helper()
		var got string
		if err := db.QueryRowContext(ctx, "SELECT string_agg(label, '|' ORDER BY id) FROM "+relation).Scan(&got); err != nil || got != want {
			t.Fatalf("labels = %q, want %q; error = %v", got, want, err)
		}
	}
	preview := func() OperationView {
		return inspection(PostgresPreviewRequest{Schema: schema, Table: name})
	}

	snapshot := preview()
	if !snapshot.Result.Table.EditCandidate || !snapshot.Result.Table.Columns[4].Generated {
		t.Fatal("ordinary keyed table or generated column was misclassified")
	}
	expectCode(apply(snapshot, DraftChange{Row: 0, Column: 4, Text: "Invalid"}), "validation")
	changes := []DraftChange{{Row: 0, Column: 2, Text: "Updated"}, {Row: 1, Column: 2, Text: "Updated"}}
	expectCode(apply(snapshot, changes...), "constraint")
	labels("First|Second")

	exec("UPDATE " + relation + " SET label='second' WHERE id=9223372036854775807")
	changes[1].Text = "Other"
	expectCode(apply(snapshot, changes...), "conflict")
	labels("First|second")

	filtered := inspection(PostgresPreviewRequest{Schema: schema, Table: name,
		SortColumn: "id", SortDirection: "desc", Filters: []PostgresPreviewFilter{{Column: "label", Op: "contains", Value: "second"}}})
	op := apply(filtered, DraftChange{Row: 0, Column: 2, Text: "Changed second"}, DraftChange{Row: 0, Column: 3, Null: true})
	if op.Error != nil || op.Result.AffectedRows != "1" {
		t.Fatalf("filtered apply failed: %+v", op.Error)
	}
	labels("First|Changed second")
	if op := apply(preview(), DraftChange{Row: 0, Column: 3, Text: ""}); op.Error != nil {
		t.Fatal(op.Error)
	}
	var empty, nulls int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FILTER (WHERE note=''),COUNT(*) FILTER (WHERE note IS NULL) FROM "+relation).Scan(&empty, &nulls); err != nil || empty != 1 || nulls != 1 {
		t.Fatalf("empty=%d null=%d err=%v", empty, nulls, err)
	}
	if retry := s.StartApply(ApplyRequest{InspectionID: filtered.ID, Changes: changes}); retry.Error == nil {
		t.Fatal("already applied preview was accepted again")
	}

	exec("ALTER TABLE " + relation + " ADD CONSTRAINT deferred_note UNIQUE(note) DEFERRABLE INITIALLY DEFERRED")
	expectCode(apply(preview(), DraftChange{Row: 0, Column: 3, Text: "duplicate"}, DraftChange{Row: 1, Column: 3, Text: "duplicate"}), "constraint")
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FILTER (WHERE note=''),COUNT(*) FILTER (WHERE note IS NULL) FROM "+relation).Scan(&empty, &nulls); err != nil || empty != 1 || nulls != 1 {
		t.Fatalf("deferred constraint changed notes: empty=%d null=%d err=%v", empty, nulls, err)
	}

	snapshot = preview()
	exec("ALTER TABLE " + relation + " ADD COLUMN extra text")
	expectCode(apply(snapshot, DraftChange{Row: 0, Column: 2, Text: "Stale"}), "schema_changed")

	snapshot = preview()
	connector, err := postgresConnector(cfg)
	if err != nil {
		t.Fatal(err)
	}
	faultDB := sql.OpenDB(commitFaultConnector{connector})
	c.db = faultDB
	defer func() {
		c.db = db
		faultDB.Close()
	}()
	op = apply(snapshot, DraftChange{Row: 0, Column: 2, Text: "Committed"})
	if op.Error == nil || op.Error.Code != "commit_unknown" || !op.Error.OutcomeUnknown {
		t.Fatalf("expected unconfirmed commit, got %+v", op.Error)
	}
	labels("Committed|Changed second")
	if retry := s.StartApply(ApplyRequest{InspectionID: snapshot.ID, Changes: changes}); retry.Error == nil {
		t.Fatal("unconfirmed preview was accepted again")
	}
}
