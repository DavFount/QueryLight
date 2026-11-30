//go:build integration

package application

import (
	"context"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestLiveDisconnectAndShutdownRollbackOwnedWork(t *testing.T) {
	for _, fixture := range []struct {
		name, engine, schema, env string
		port                      int
	}{
		{"PostgreSQL", enginePostgres, "editing_fixture", "QUERYLIGHT_POSTGRES_PORT", 15432},
		{"MariaDB", "mysql", "querylight_test", "QUERYLIGHT_MARIADB_PORT", 13306},
		{"MySQL", "mysql", "querylight_test", "QUERYLIGHT_MYSQL_PORT", 13307},
	} {
		for _, action := range []string{"disconnect", "shutdown"} {
			t.Run(fixture.name+"/"+action, func(t *testing.T) {
				port := fixture.port
				if value := os.Getenv(fixture.env); value != "" {
					parsed, err := strconv.Atoi(value)
					if err != nil {
						t.Fatal(err)
					}
					port = parsed
				}
				config := ConnectionConfig{Engine: fixture.engine, Host: "127.0.0.1", Port: port,
					Database: "querylight_test", User: "querylight", Password: "querylight-local-only"}
				ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
				defer cancel()
				observer, fail := openDB(ctx, config)
				if fail != nil {
					t.Fatal(fail)
				}
				defer observer.Close()
				table := qualifiedTableName(fixture.engine, fixture.schema, "lifecycle_"+uuid.NewString()[:12])
				if _, err := observer.ExecContext(ctx, "CREATE TABLE "+table+" (id integer PRIMARY KEY)"); err != nil {
					t.Fatal(err)
				}
				defer func() {
					if _, err := observer.ExecContext(ctx, "DROP TABLE "+table); err != nil {
						t.Error("fixture cleanup failed", err)
					}
				}()
				service := NewService(context.Background())
				defer service.Shutdown()
				reply := service.Connect(config, false)
				if reply.Error != nil {
					t.Fatal(reply.Error)
				}
				id := reply.Connection.ID
				editor := service.OpenEditor(id, fixture.schema)
				if editor.Error != nil {
					t.Fatal(editor.Error)
				}
				run := func(request ExecutionRequest) OperationView {
					t.Helper()
					request.EditorID = editor.ID
					request.Mode = "statement"
					start := service.StartExecution(request)
					if start.Error != nil {
						t.Fatal(start.Error)
					}
					defer service.ReleaseOperation(start.ID)
					result := await(t, service, start.ID)
					if result.Error != nil {
						t.Fatal(result.Error)
					}
					return result
				}
				if result := run(ExecutionRequest{Transaction: "begin"}); result.TransactionState != "open" {
					t.Fatal("transaction not opened")
				}
				run(ExecutionRequest{SQL: "INSERT INTO " + table + " VALUES (1)"})
				slowSQL := "SELECT SLEEP(15)"
				if fixture.engine == enginePostgres {
					slowSQL = "SELECT pg_sleep(15)"
				}
				slow := service.StartExecution(ExecutionRequest{EditorID: editor.ID, SQL: slowSQL, Mode: "rows"})
				if slow.Error != nil {
					t.Fatal(slow.Error)
				}
				// Allow the server call to begin; the operation must still be owned.
				time.Sleep(150 * time.Millisecond)
				if service.GetOperation(slow.ID).Status != "running" {
					t.Fatal("slow operation did not stay running")
				}
				start := time.Now()
				if action == "disconnect" {
					service.Disconnect(id)
				} else {
					service.Shutdown()
				}
				if time.Since(start) > 5*time.Second {
					t.Fatal("cleanup waited for slow query instead of cancelling")
				}
				if service.HasOpenWork() {
					t.Fatal("cleanup retained owned work")
				}
				service.mu.Lock()
				connections, editors, operations := len(service.connections), len(service.editors), len(service.operations)
				service.mu.Unlock()
				if connections != 0 || editors != 0 || operations != 0 {
					t.Fatal("cleanup retained registry entries")
				}
				if result := service.StartExecution(ExecutionRequest{EditorID: editor.ID, SQL: "SELECT 1", Mode: "rows"}); result.Error == nil || !result.Error.SessionLost {
					t.Fatal("closed session was reusable")
				}
				var count int
				if err := observer.QueryRowContext(ctx, "SELECT count(*) FROM "+table).Scan(&count); err != nil || count != 0 {
					t.Fatalf("uncommitted write survived connection cleanup: count=%d err=%v", count, err)
				}
				if action == "disconnect" {
					reconnected := service.Connect(config, false)
					if reconnected.Error != nil || reconnected.Connection.ID == id {
						t.Fatal("explicit reconnect failed to create fresh ownership")
					}
				}
			})
		}
	}
}
