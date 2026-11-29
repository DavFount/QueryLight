//go:build integration

package application

import (
	"context"
	"os"
	"strconv"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"querylight/internal/database"
)

func TestLiveTableCreateRenameAndDrop(t *testing.T) {
	fixtures := []struct {
		name, engine, schema, env string
		port                      int
	}{
		{"PostgreSQL", enginePostgres, "editing_fixture", "QUERYLIGHT_POSTGRES_PORT", 15432},
		{"MariaDB", "mysql", "querylight_test", "QUERYLIGHT_MARIADB_PORT", 13306},
		{"MySQL", "mysql", "querylight_test", "QUERYLIGHT_MYSQL_PORT", 13307},
	}
	for _, fixture := range fixtures {
		t.Run(fixture.name, func(t *testing.T) {
			port := fixture.port
			if env := os.Getenv(fixture.env); env != "" {
				parsed, err := strconv.Atoi(env)
				if err != nil {
					t.Fatal(err)
				}
				port = parsed
			}
			ctx := context.Background()
			service := NewService(ctx)
			defer service.Shutdown()
			conn := service.Connect(ConnectionConfig{Engine: fixture.engine, Host: "127.0.0.1", Port: port, Database: "querylight_test",
				User: "querylight", Password: "querylight-local-only"}, false)
			if conn.Error != nil {
				t.Fatal(conn.Error)
			}
			t.Log(conn.Connection.Version)
			id := conn.Connection.ID
			db := service.connections[id].db
			oldName := "rename_" + uuid.NewString()
			newName := oldName + " ` \""
			qualify := func(name string) string {
				if fixture.engine == enginePostgres {
					return pgx.Identifier{fixture.schema, name}.Sanitize()
				}
				return database.QuoteIdentifier(fixture.schema) + "." + database.QuoteIdentifier(name)
			}
			exec := func(statement string) {
				t.Helper()
				if _, err := db.ExecContext(ctx, statement); err != nil {
					t.Fatal(err)
				}
			}
			literal := "café \\ '"
			create := CreateObjectRequest{ConnectionID: id, Schema: fixture.schema, Table: oldName, Columns: []CreateColumn{
				{Name: "id", Type: "integer", PrimaryKey: true, DefaultMode: "identity"},
				{Name: "note", Type: "text", Nullable: true, DefaultMode: "value", DefaultValue: literal},
				{Name: "quantity", Type: "integer", Nullable: true},
			}}
			if preview := service.PreviewCreateObject(create); preview.Error != nil || preview.SQL == "" {
				t.Fatal(preview)
			}
			creation := service.StartCreateObject(create)
			if creation.Error != nil {
				t.Fatal(creation.Error)
			}
			if op := await(t, service, creation.ID); op.Error != nil {
				t.Fatal(op.Error)
			}
			service.ReleaseOperation(creation.ID)
			defer func() {
				for _, name := range []string{oldName, newName} {
					if _, err := db.ExecContext(ctx, "DROP TABLE IF EXISTS "+qualify(name)); err != nil {
						t.Error(err)
					}
				}
			}()
			inspect := func() OperationView {
				t.Helper()
				start := service.StartInspection(id, fixture.schema, oldName)
				if start.Error != nil {
					t.Fatal(start.Error)
				}
				op := await(t, service, start.ID)
				if op.Error != nil {
					t.Fatal(op.Error)
				}
				t.Cleanup(func() { service.ReleaseOperation(start.ID) })
				return op
			}
			applyRows := func(req ApplyRequest, code string) {
				t.Helper()
				start := service.StartApply(req)
				if start.Error != nil {
					t.Fatal(start.Error)
				}
				defer service.ReleaseOperation(start.ID)
				op := await(t, service, start.ID)
				if code == "" && op.Error != nil || code != "" && (op.Error == nil || op.Error.Code != code) {
					t.Fatalf("wanted %q, got %+v", code, op.Error)
				}
			}
			applyRows(ApplyRequest{InspectionID: inspect().ID, Inserts: []InsertDraft{
				{}, {Values: []InsertValue{{Column: "note", Mode: "null"}}},
				{Values: []InsertValue{{Column: "note", Mode: "value", Text: ""}}},
			}}, "")
			inserted := inspect()
			rows := inserted.Result.Rows
			if len(rows) != 3 || rows[0][1].Value != literal || rows[1][1].Kind != "null" || rows[2][1].Kind != "text" || rows[2][1].Value != "" {
				t.Fatalf("default, NULL, and empty values differ: %+v", rows)
			}
			exec("UPDATE " + qualify(oldName) + " SET note='changed' WHERE id=2")
			applyRows(ApplyRequest{InspectionID: inserted.ID, Deletes: []int{1}}, "conflict")
			applyRows(ApplyRequest{InspectionID: inspect().ID, Changes: []DraftChange{{Row: 0, Column: 2, Text: "42"}}, Deletes: []int{1, 2}}, "")
			updated := inspect()
			if values := updated.Result.Rows; len(values) != 1 || values[0][2].Value != "42" {
				t.Fatalf("typed edit and deletion results: %+v", values)
			}
			var generated int
			var stored string
			if err := db.QueryRowContext(ctx, "SELECT id,note FROM "+qualify(oldName)).Scan(&generated, &stored); err != nil || generated != 1 || stored != literal {
				t.Fatalf("unexpected created defaults (%d, %q): %v", generated, stored, err)
			}
			req := RenameTableRequest{ConnectionID: id, Schema: fixture.schema, Table: oldName, NewName: newName}
			if preview := service.PreviewTableRename(req); preview.Error != nil || preview.SQL == "" {
				t.Fatal(preview)
			}
			reply := service.StartTableRename(req)
			if reply.Error != nil {
				t.Fatal(reply.Error)
			}
			if result := await(t, service, reply.ID); result.Error != nil {
				t.Fatal(result.Error)
			}
			var value int
			if err := db.QueryRowContext(ctx, "SELECT id FROM "+qualify(newName)).Scan(&value); err != nil || value != generated {
				t.Fatalf("renamed table data = %d, err = %v", value, err)
			}
			if tables := service.ListTables(id, fixture.schema); tables.Error != nil {
				t.Fatal(tables.Error)
			} else {
				for _, table := range tables.Tables {
					if table.Name == oldName {
						t.Fatal("old table name is still in the explorer")
					}
				}
			}
			drop := DropTableRequest{ConnectionID: id, Schema: fixture.schema, Table: newName}
			if preview := service.PreviewTableDrop(drop); preview.Error != nil || preview.SQL == "" {
				t.Fatal(preview)
			}
			if denied := service.StartTableDrop(drop); denied.Error == nil {
				t.Fatal("missing confirmation accepted")
			}
			drop.Confirmation = newName
			child := qualify(oldName + "_child")
			exec("CREATE TABLE " + child + " (id integer PRIMARY KEY, FOREIGN KEY (id) REFERENCES " + qualify(newName) + " (id))")
			defer func() { exec("DROP TABLE IF EXISTS " + child) }()
			apply := func() OperationView {
				t.Helper()
				action := service.StartTableDrop(drop)
				if action.Error != nil {
					t.Fatal(action.Error)
				}
				defer service.ReleaseOperation(action.ID)
				return await(t, service, action.ID)
			}
			if blocked := apply(); blocked.Error == nil || blocked.Error.OutcomeUnknown {
				t.Fatal("expected a confirmed dependency error")
			}
			exec("DROP TABLE " + child)
			if dropped := apply(); dropped.Error != nil {
				t.Fatal(dropped.Error)
			}
			if tables := service.ListTables(id, fixture.schema); tables.Error != nil {
				t.Fatal(tables.Error)
			} else {
				for _, table := range tables.Tables {
					if table.Name == newName {
						t.Fatal("deleted table is still in the explorer")
					}
				}
			}

		})
	}
}
