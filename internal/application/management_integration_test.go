//go:build integration

package application

import (
	"context"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestLiveManagement(t *testing.T) {
	for _, fixture := range []struct {
		name, engine, schema, env string
		port                      int
	}{
		{"PostgreSQL", enginePostgres, "editing_fixture", "QUERYLIGHT_POSTGRES_PORT", 15432},
		{"MariaDB", "mysql", "querylight_test", "QUERYLIGHT_MARIADB_PORT", 13306},
		{"MySQL", "mysql", "querylight_test", "QUERYLIGHT_MYSQL_PORT", 13307},
	} {
		t.Run(fixture.name, func(t *testing.T) {
			port := fixture.port
			if value := os.Getenv(fixture.env); value != "" {
				n, err := strconv.Atoi(value)
				if err != nil {
					t.Fatal(err)
				}
				port = n
			}
			ctx := context.Background()
			service := NewService(ctx)
			defer service.Shutdown()
			config := ConnectionConfig{Engine: fixture.engine, Host: "127.0.0.1", Port: port, Database: "querylight_test", User: "querylight", Password: "querylight-local-only"}
			connected := service.Connect(config, false)
			if connected.Error != nil {
				t.Fatal(connected.Error)
			}
			id := connected.Connection.ID
			db := service.connections[id].db
			name := "manager_" + uuid.NewString()[:12]
			table := qualifiedTableName(fixture.engine, fixture.schema, name)
			exec := func(statement string) {
				t.Helper()
				if _, err := db.ExecContext(ctx, statement); err != nil {
					t.Fatal(err)
				}
			}
			exec("CREATE TABLE " + table + " (id integer PRIMARY KEY)")
			defer exec("DROP TABLE " + table)
			op := func(start ActionReply) OperationView {
				t.Helper()
				if start.Error != nil {
					t.Fatal(start.Error)
				}
				defer service.ReleaseOperation(start.ID)
				operation := await(t, service, start.ID)
				if operation.Error != nil {
					t.Fatal(operation.Error)
				}
				return operation
			}
			edit := TableDesignRequest{ConnectionID: id, Schema: fixture.schema, Table: name, Action: "add", Column: CreateColumn{Name: "note", Type: "varchar(40)", Nullable: true}}
			op(service.StartTableDesign(edit))
			edit.Action, edit.Existing, edit.Column.Name = "rename", "note", "renamed_note"
			op(service.StartTableDesign(edit))
			edit.Action, edit.Existing, edit.Column.Type = "type", "renamed_note", "varchar(80)"
			op(service.StartTableDesign(edit))
			edit.Action, edit.Column.DefaultValue = "set_default", "fixture default"
			op(service.StartTableDesign(edit))
			edit.Action = "drop_default"
			op(service.StartTableDesign(edit))
			edit.Action, edit.Existing, edit.Column.Name = "index", "renamed_note", name+"_idx"
			op(service.StartTableDesign(edit))
			edit.Action, edit.Columns, edit.Column.Name = "index", []string{"renamed_note", "id"}, name+"_composite"
			op(service.StartTableDesign(edit))
			edit.Action, edit.Columns, edit.Column.Name = "check", []string{"id"}, name+"_check"
			edit.Comparison, edit.CheckValue = ">=", "0"
			op(service.StartTableDesign(edit))
			childName := name + "_child"
			child := qualifiedTableName(fixture.engine, fixture.schema, childName)
			childType := "integer"
			if fixture.engine != enginePostgres {
				childType = "text"
			}
			exec("CREATE TABLE " + child + " (id " + childType + ")")
			defer exec("DROP TABLE " + child)
			foreign := TableDesignRequest{ConnectionID: id, Schema: fixture.schema, Table: childName, Action: "foreign", Columns: []string{"id"},
				Column: CreateColumn{Name: name + "_fk"}, ReferenceSchema: fixture.schema, ReferenceTable: name, ReferenceColumn: "id"}
			if fixture.engine != enginePostgres {
				denied := service.PreviewTableDesign(foreign)
				if denied.Error == nil || denied.Error.Code != "foreign_key_type" {
					t.Fatalf("expected type mismatch, got %+v", denied.Error)
				}
				op(service.StartTableDesign(TableDesignRequest{ConnectionID: id, Schema: fixture.schema, Table: childName, Action: "type", Existing: "id", Column: CreateColumn{Type: "integer"}}))
			}
			op(service.StartTableDesign(foreign))

			structure := service.GetTableStructure(id, fixture.schema, name)
			if structure.Error != nil || len(structure.Columns) != 2 || len(structure.Constraints) < 2 || len(structure.Indexes) < 3 {
				t.Fatalf("unexpected table structure: %+v", structure)
			}
			if structure.Columns[1].Name != "renamed_note" || !strings.Contains(structure.Columns[1].Type, "80") {
				t.Fatalf("unexpected live column: %+v", structure.Columns[1])
			}
			childStructure := service.GetTableStructure(id, fixture.schema, childName)
			foundForeign := false
			for _, key := range childStructure.Constraints {
				if key.Kind == "FOREIGN KEY" && key.Columns == "id" {
					foundForeign = true
				}
			}
			if childStructure.Error != nil || !foundForeign {
				t.Fatalf("foreign key missing from structure: %+v", childStructure)
			}

			editor := service.OpenEditor(id, fixture.schema)
			if editor.Error != nil {
				t.Fatal(editor.Error)
			}
			defer service.CloseEditor(editor.ID)
			run := func(action, statement, state string) OperationView {
				t.Helper()
				result := op(service.StartExecution(ExecutionRequest{EditorID: editor.ID, Transaction: action, SQL: statement, Mode: "statement"}))
				if result.TransactionState != state {
					t.Fatalf("transaction state: expected %s, got %s after %s %s", state, result.TransactionState, action, statement)
				}
				return result
			}
			run("begin", "", "open")
			run("", "INSERT INTO "+table+" (id, renamed_note) VALUES (1, NULL)", "open")
			run("rollback", "", "idle")
			run("begin", "", "open")
			run("", "INSERT INTO "+table+" (id, renamed_note) VALUES (2, NULL)", "open")
			run("commit", "", "idle")
			if fixture.engine != "postgresql" {
				run("begin", "", "open")
				run("", "INSERT INTO "+table+" (id, renamed_note) VALUES (3, NULL)", "open")
				result := run("", "ALTER TABLE "+table+" ADD COLUMN after_commit integer", "idle")
				if result.TransactionNotice == "" {
					t.Fatal("implicit commit notice missing")
				}
			} else {
				types := service.ListColumnTypes(id)
				if types.Error != nil || len(types.Types) == 0 {
					t.Fatal("missing PostgreSQL types", types.Error)
				}
			}
			var min int
			if err := db.QueryRowContext(ctx, "SELECT min(id) FROM "+table).Scan(&min); err != nil || min != 2 {
				t.Fatalf("rollback/commit result %d: %v", min, err)
			}

			csvName := name + "_csv"
			csvTable := qualifiedTableName(fixture.engine, fixture.schema, csvName)
			identity := "integer AUTO_INCREMENT PRIMARY KEY"
			if fixture.engine == enginePostgres {
				identity = "integer GENERATED BY DEFAULT AS IDENTITY PRIMARY KEY"
			}
			exec("CREATE TABLE " + csvTable + " (id " + identity + ", label varchar(32) NOT NULL UNIQUE, note varchar(32) DEFAULT 'server', empty_value varchar(16))")
			defer exec("DROP TABLE " + csvTable)
			openPreview := func() string {
				t.Helper()
				inspection := service.StartInspection(id, fixture.schema, csvName)
				if inspection.Error != nil {
					t.Fatal(inspection.Error)
				}
				outcome := await(t, service, inspection.ID)
				if outcome.Error != nil {
					t.Fatal(outcome.Error)
				}
				t.Cleanup(func() { service.ReleaseOperation(inspection.ID) })
				return inspection.ID
			}
			load := func(inspection, contents string) CSVImportRequest {
				t.Helper()
				file := t.TempDir() + "/fixture.csv"
				if err := os.WriteFile(file, []byte(contents), 0600); err != nil {
					t.Fatal(err)
				}
				source := service.LoadCSVSource(inspection, file)
				if source.Error != nil {
					t.Fatal(source.Error)
				}
				t.Cleanup(func() { service.ReleaseCSVSource(source.Token) })
				return CSVImportRequest{Token: source.Token, Delimiter: "comma", Header: true, Mappings: []CSVColumnMapping{
					{Source: 0, Column: "label", Empty: "value"}, {Source: 1, Column: "note", Empty: "default"}, {Source: 2, Column: "empty_value", Empty: "value"},
				}}
			}
			bad := load(openPreview(), "label,note,empty_value\nfirst,,\nfirst,duplicate,\n")
			attempted := service.StartCSVImport(bad)
			if attempted.Error != nil {
				t.Fatal(attempted.Error)
			}
			rejected := await(t, service, attempted.ID)
			service.ReleaseOperation(attempted.ID)
			if rejected.Error == nil || !strings.Contains(rejected.Error.Message, "CSV line 3") || rejected.Error.OutcomeUnknown {
				t.Fatalf("expected line-specific rollback: %+v", rejected.Error)
			}
			var count int
			if err := db.QueryRowContext(ctx, "SELECT count(*) FROM "+csvTable).Scan(&count); err != nil || count != 0 {
				t.Fatalf("failed import left %d rows: %v", count, err)
			}
			input := load(openPreview(), "label,note,empty_value\nfirst,,\nsecond,explicit,\n")
			input.Mappings[2].Empty = "null"
			previewCSV := service.PreviewCSVImport(input)
			if previewCSV.Error != nil || previewCSV.RowCount != 2 {
				t.Fatalf("invalid review: %+v", previewCSV)
			}
			imported := op(service.StartCSVImport(input))
			if imported.Result.AffectedRows != "2" {
				t.Fatalf("unexpected imported count: %+v", imported.Result)
			}
			var note string
			if err := db.QueryRowContext(ctx, "SELECT note FROM "+csvTable+" WHERE label='first' AND empty_value IS NULL").Scan(&note); err != nil || note != "server" {
				t.Fatalf("stored CSV values: %q, %v", note, err)
			}
			// A repeated import must roll back even when its first row was valid.
			repeated := load(openPreview(), "label,note,empty_value\nthird,,\nfirst,duplicate,\n")
			attempted = service.StartCSVImport(repeated)
			if attempted.Error != nil {
				t.Fatal(attempted.Error)
			}
			rejected = await(t, service, attempted.ID)
			service.ReleaseOperation(attempted.ID)
			if rejected.Error == nil || rejected.Error.OutcomeUnknown || !strings.Contains(rejected.Error.Message, "CSV line 3") {
				t.Fatal("repeat import did not report confirmed rollback")
			}
			if err := db.QueryRowContext(ctx, "SELECT count(*) FROM "+csvTable).Scan(&count); err != nil || count != 2 {
				t.Fatal("repeat import partially changed existing data", err)
			}
			additional := load(openPreview(), "label,note,empty_value\nthird,,\nfourth,,\n")
			if result := op(service.StartCSVImport(additional)); result.Result.AffectedRows != "2" {
				t.Fatal("corrected repeat import did not succeed")
			}
			if err := db.QueryRowContext(ctx, "SELECT count(*) FROM "+csvTable).Scan(&count); err != nil || count != 4 {
				t.Fatal("corrected repeat import stored wrong row count", err)
			}

			admin := config
			admin.User, admin.Password = "root", "querylight-root-local-only"
			if fixture.engine == enginePostgres {
				admin.User = "postgres"
			}
			adminConnection := service.Connect(admin, false)
			if adminConnection.Error != nil {
				t.Fatal(adminConnection.Error)
			}
			adminID := adminConnection.Connection.ID
			adminDB := service.connections[adminID].db
			host := service.AccountClientHost(adminID)
			if host.Error != nil {
				t.Fatal(host.Error)
			}
			if fixture.engine != enginePostgres {
				t.Logf("database sees the host-published client as %s", host.Host)
			}
			req := AccessRequest{ConnectionID: adminID, Action: "create", Role: name, Host: host.Host, Password: "Fixture-'Pass_2026"}
			if preview := service.PreviewAccess(req); preview.Error != nil || preview.SQL == "" || strings.Contains(preview.SQL, req.Password) {
				t.Fatal("invalid access preview")
			}
			op(service.StartAccess(req))
			account := quoteTableIdentifier(fixture.engine, name)
			if fixture.engine != enginePostgres {
				account = "'" + name + "'@'" + host.Host + "'"
			}
			defer func() {
				statement := "DROP USER " + account
				if fixture.engine == enginePostgres {
					statement = "DROP ROLE " + account
				}
				if _, err := adminDB.ExecContext(ctx, statement); err != nil {
					t.Error(err)
				}
			}()
			req.Action, req.Scope, req.Schema, req.Object = "grant", "table", fixture.schema, name
			req.Privileges = []string{"SELECT", "INSERT"}
			op(service.StartAccess(req))
			check := service.CheckAccess(req)
			if check.Error != nil || !check.Allowed || len(check.Granted) != 2 {
				t.Fatalf("grant not visible: %+v", check)
			}
			if fixture.engine == enginePostgres {
				schemaGrant := req
				schemaGrant.Scope, schemaGrant.Object, schemaGrant.Privileges = "schema", "", []string{"USAGE"}
				op(service.StartAccess(schemaGrant))
				defer func() { schemaGrant.Action = "revoke"; op(service.StartAccess(schemaGrant)) }()
			}
			newConfig := config
			newConfig.User, newConfig.Password = req.Role, req.Password
			login := service.Connect(newConfig, false)
			if login.Error != nil {
				t.Fatalf("new account could not log in: %+v", login.Error)
			}
			var authenticated string
			if fixture.engine == enginePostgres {
				if err := service.connections[login.Connection.ID].db.QueryRowContext(ctx, "SELECT CURRENT_USER").Scan(&authenticated); err != nil {
					t.Fatal(err)
				}
			} else {
				if err := service.connections[login.Connection.ID].db.QueryRowContext(ctx, "SELECT CURRENT_USER()").Scan(&authenticated); err != nil {
					t.Fatal(err)
				}
			}
			expected := name
			if fixture.engine != enginePostgres {
				expected += "@" + host.Host
			}
			if authenticated != expected {
				t.Fatalf("authenticated as %q; want %q", authenticated, expected)
			}
			var readable int
			if err := service.connections[login.Connection.ID].db.QueryRowContext(ctx, "SELECT min(id) FROM "+table).Scan(&readable); err != nil || readable != 2 {
				t.Fatalf("new account could not use granted privilege: %v", err)
			}
			service.Disconnect(login.Connection.ID)

			req.Action = "revoke"
			op(service.StartAccess(req))
			check = service.CheckAccess(req)
			if check.Error != nil || check.Allowed || len(check.Granted) != 0 {
				t.Fatalf("revoke not visible: %+v", check)
			}
			if fixture.engine != enginePostgres {
				req.Action, req.Scope = "grant", "database"
				preview := service.PreviewAccess(req)
				if preview.Error != nil || !strings.Contains(preview.SQL, `querylight\_test`) {
					t.Fatalf("database scope must use literal underscore by default: %+v", preview)
				}
				op(service.StartAccess(req))
				if result := service.CheckAccess(req); result.Error != nil || len(result.Granted) != 2 {
					t.Fatalf("database grant not visible: %+v", result)
				}
				req.Action = "revoke"
				op(service.StartAccess(req))
			}

		})
	}
}
