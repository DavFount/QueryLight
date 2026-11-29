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

func TestLiveTableRename(t *testing.T) {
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
			exec("CREATE TABLE " + qualify(oldName) + " (id integer PRIMARY KEY)")
			defer func() {
				for _, name := range []string{oldName, newName} {
					if _, err := db.ExecContext(ctx, "DROP TABLE IF EXISTS "+qualify(name)); err != nil {
						t.Error(err)
					}
				}
			}()
			exec("INSERT INTO " + qualify(oldName) + " VALUES (42)")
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
			if err := db.QueryRowContext(ctx, "SELECT id FROM "+qualify(newName)).Scan(&value); err != nil || value != 42 {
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
		})
	}
}
