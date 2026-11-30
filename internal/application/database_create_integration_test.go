//go:build integration

package application

import (
	"context"
	"os"
	"strconv"
	"testing"

	"github.com/google/uuid"
)

func TestLiveDatabaseCreation(t *testing.T) {
	for _, fixture := range []struct {
		name, engine, env string
		port              int
	}{
		{"PostgreSQL", enginePostgres, "QUERYLIGHT_POSTGRES_PORT", 15432},
		{"MariaDB", engineMySQL, "QUERYLIGHT_MARIADB_PORT", 13306},
		{"MySQL", engineMySQL, "QUERYLIGHT_MYSQL_PORT", 13307},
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
			cfg := ConnectionConfig{Engine: fixture.engine, Host: "127.0.0.1", Port: port, User: "root", Password: "querylight-root-local-only", Database: "querylight_test"}
			if fixture.engine == enginePostgres {
				cfg.User = "postgres"
			}
			ctx := context.Background()
			control, fail := openDB(ctx, cfg)
			if fail != nil {
				t.Fatal(fail)
			}
			service := NewService(ctx)
			suffix := uuid.NewString()[:12]
			name := "qa_database_" + suffix + " ` \""
			deniedName := "qa_database_denied_" + suffix
			role := "qa_db_role_" + suffix
			account := "'" + role + "'@'%'"
			if fixture.engine == enginePostgres {
				account = quoteTableIdentifier(fixture.engine, role)
			}
			roleMade, attempted, deniedAttempted := false, false, false
			defer func() {
				service.Shutdown()
				for _, target := range []struct {
					name      string
					attempted bool
				}{{name, attempted}, {deniedName, deniedAttempted}} {
					if target.attempted {
						if _, err := control.ExecContext(ctx, "DROP DATABASE IF EXISTS "+quoteTableIdentifier(fixture.engine, target.name)); err != nil {
							t.Error("database fixture cleanup", err)
						}
					}
				}
				if roleMade {
					statement := "DROP USER " + account
					if fixture.engine == enginePostgres {
						statement = "DROP ROLE " + account
					}
					if _, err := control.ExecContext(ctx, statement); err != nil {
						t.Error("role fixture cleanup", err)
					}
				}
				control.Close()
			}()
			connected := service.Connect(cfg, false)
			if connected.Error != nil {
				t.Fatal(connected.Error)
			}
			id := connected.Connection.ID
			t.Log(connected.Connection.Version)
			request := CreateDatabaseRequest{ConnectionID: id, Name: name, Confirmation: name}
			if status := service.CheckDatabase(request); status.Error != nil || status.Exists {
				t.Fatal("fresh database name unavailable", status.Error)
			}
			preview := service.PreviewCreateDatabase(request)
			if preview.Error != nil || preview.SQL != "CREATE DATABASE "+quoteTableIdentifier(fixture.engine, name) {
				t.Fatal("bad database review", preview.Error)
			}
			unconfirmed := request
			unconfirmed.Confirmation = ""
			if reply := service.StartCreateDatabase(unconfirmed); reply.Error == nil || reply.Error.Code != "confirmation" {
				t.Fatal("missing confirmation accepted")
			}
			finish := func(start ActionReply, want string) OperationView {
				t.Helper()
				if start.Error != nil {
					t.Fatal(start.Error)
				}
				defer service.ReleaseOperation(start.ID)
				op := await(t, service, start.ID)
				if (want == "" && op.Error != nil) || (want != "" && (op.Error == nil || op.Error.Code != want || op.Error.OutcomeUnknown)) {
					t.Fatalf("want %q, got %+v", want, op.Error)
				}
				return op
			}
			editor := service.OpenEditor(id, "")
			if editor.Error != nil {
				t.Fatal(editor.Error)
			}
			finish(service.StartExecution(ExecutionRequest{EditorID: editor.ID, Transaction: "begin", Mode: "statement"}), "")
			// CREATE DATABASE must not inherit the user's open editor transaction.
			attempted = true
			finish(service.StartCreateDatabase(request), "")
			if status := service.CheckDatabase(request); status.Error != nil || !status.Exists {
				t.Fatal("new database not visible", status.Error)
			}
			finish(service.StartCreateDatabase(request), "exists")
			selectDatabase := "SELECT DATABASE()"
			if fixture.engine == enginePostgres {
				selectDatabase = "SELECT current_database()"
			}
			original := finish(service.StartExecution(ExecutionRequest{EditorID: editor.ID, SQL: selectDatabase, Mode: "rows"}), "")
			if original.TransactionState != "open" || original.Result.Rows[0][0].Value != "querylight_test" {
				t.Fatal("creation changed the original editor context/transaction")
			}
			finish(service.StartExecution(ExecutionRequest{EditorID: editor.ID, Transaction: "rollback", Mode: "statement"}), "")
			newConfig := cfg
			newConfig.Database = name
			newConnection := service.Connect(newConfig, false)
			if newConnection.Error != nil {
				t.Fatal("explicit new-database login", newConnection.Error)
			}
			newEditor := service.OpenEditor(newConnection.Connection.ID, "")
			if newEditor.Error != nil {
				t.Fatal(newEditor.Error)
			}
			selected := finish(service.StartExecution(ExecutionRequest{EditorID: newEditor.ID, SQL: selectDatabase, Mode: "rows"}), "")
			if selected.Result.Rows[0][0].Value != name {
				t.Fatal("new connection did not use the created database")
			}
			service.Disconnect(newConnection.Connection.ID)
			statement := "CREATE USER " + account + " IDENTIFIED BY 'synthetic-creation-only'"
			if fixture.engine == enginePostgres {
				statement = "CREATE ROLE " + account + " LOGIN NOCREATEDB PASSWORD 'synthetic-creation-only'"
			}
			if _, err := control.ExecContext(ctx, statement); err != nil {
				t.Fatal(err)
			}
			roleMade = true
			if fixture.engine != enginePostgres {
				if _, err := control.ExecContext(ctx, "GRANT SELECT ON querylight_test.fixture_ready TO "+account); err != nil {
					t.Fatal(err)
				}
			}
			restricted := cfg
			restricted.User = role
			restricted.Password = "synthetic-creation-only"
			limited := service.Connect(restricted, false)
			if limited.Error != nil {
				t.Fatal(limited.Error)
			}
			request.ConnectionID = limited.Connection.ID
			request.Name = deniedName
			request.Confirmation = deniedName
			if status := service.CheckDatabase(request); status.Error != nil || status.Exists {
				t.Fatal("fresh restricted target unavailable", status.Error)
			}
			deniedAttempted = true
			finish(service.StartCreateDatabase(request), "permission")
			request.ConnectionID = id
			if status := service.CheckDatabase(request); status.Error != nil || status.Exists {
				t.Fatal("denied creation changed server state", status.Error)
			}
		})
	}
}
