//go:build integration

package application

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"io"
	"net"
	"os"
	"strconv"
	"testing"

	"github.com/go-sql-driver/mysql"
	"github.com/google/uuid"
	"querylight/internal/database"
)

func TestLiveApplyDrafts(t *testing.T) {
	for _, fixture := range []struct {
		name, env string
		port      int
	}{{"MariaDB", "QUERYLIGHT_MARIADB_PORT", 13306}, {"MySQL", "QUERYLIGHT_MYSQL_PORT", 13307}} {
		t.Run(fixture.name, func(t *testing.T) {
			port := fixture.port
			if value := os.Getenv(fixture.env); value != "" {
				var err error
				port, err = strconv.Atoi(value)
				if err != nil {
					t.Fatal(err)
				}
			}
			ctx := context.Background()
			s := NewService(ctx)
			t.Cleanup(s.Shutdown)
			cfg := ConnectionConfig{Host: "127.0.0.1", Port: port, User: "querylight",
				Password: "querylight-local-only", Database: "querylight_test"}
			reply := s.Connect(cfg, false)
			if reply.Error != nil {
				t.Fatal(reply.Error)
			}
			t.Log("server", reply.Connection.Version)
			id := reply.Connection.ID
			db := s.connections[id].db
			name := "draft_" + uuid.NewString()
			table := database.QuoteIdentifier(name)
			exec := func(query string) {
				t.Helper()
				if _, err := db.ExecContext(ctx, query); err != nil {
					t.Fatal(err)
				}
			}
			exec("CREATE TABLE " + table + " (id BIGINT UNSIGNED, token VARBINARY(4), label VARCHAR(24) UNIQUE, note CHAR(8), PRIMARY KEY (id, token)) ENGINE=InnoDB")
			t.Cleanup(func() { exec("DROP TABLE " + table) })
			exec("INSERT INTO " + table + " VALUES (18446744073709551614,X'00FF','First',NULL),(18446744073709551615,X'00FF','Second','before')")
			inspect := func() string {
				t.Helper()
				reply := s.StartInspection(id, "querylight_test", name)
				if reply.Error != nil {
					t.Fatal(reply.Error)
				}
				op := await(t, s, reply.ID)
				if op.Error != nil {
					t.Fatal(op.Error)
				}
				t.Cleanup(func() { s.ReleaseOperation(reply.ID) })
				return reply.ID
			}
			apply := func(preview string, changes ...DraftChange) OperationView {
				t.Helper()
				reply := s.StartApply(ApplyRequest{InspectionID: preview, Changes: changes})
				if reply.Error != nil {
					t.Fatal(reply.Error)
				}
				defer s.ReleaseOperation(reply.ID)
				return await(t, s, reply.ID)
			}
			labels := func(first, second string) {
				t.Helper()
				var actual string
				if err := db.QueryRowContext(ctx, "SELECT GROUP_CONCAT(label ORDER BY id SEPARATOR '|') FROM "+table).Scan(&actual); err != nil || actual != first+"|"+second {
					t.Fatalf("labels = %q, err = %v", actual, err)
				}
			}
			expectCode := func(op OperationView, code string) {
				t.Helper()
				if op.Error == nil || op.Error.Code != code || op.Error.OutcomeUnknown {
					t.Fatalf("want %s, got %+v", code, op.Error)
				}
			}
			preview := inspect()
			labels("First", "Second")
			changes := []DraftChange{{Row: 0, Column: 2, Text: "Updated"}, {Row: 1, Column: 2, Text: "Updated"}}
			expectCode(apply(preview, changes...), "constraint")
			labels("First", "Second")

			// Case-insensitive SQL equality would miss this concurrent edit.
			exec("UPDATE " + table + " SET label='second' WHERE id=18446744073709551615")
			changes[1].Text = "Other"
			expectCode(apply(preview, changes...), "conflict")
			labels("First", "second")

			preview = inspect()
			expectCode(apply(preview, DraftChange{Row: 0, Column: 3, Text: "padded "}), "value_changed")
			op := apply(preview, changes[0], DraftChange{Row: 0, Column: 3, Text: ""}, DraftChange{Row: 1, Column: 3, Null: true})
			if op.Error != nil || op.Result.AffectedRows != "2" {
				t.Fatalf("apply = %+v", op)
			}
			labels("Updated", "second")
			var empty, nul int
			if err := db.QueryRowContext(ctx, "SELECT SUM(note=''),SUM(note IS NULL) FROM "+table).Scan(&empty, &nul); err != nil || empty != 1 || nul != 1 {
				t.Fatalf("empty=%d null=%d err=%v", empty, nul, err)
			}
			if retry := s.StartApply(ApplyRequest{InspectionID: preview, Changes: changes}); retry.Error == nil {
				t.Fatal("already applied preview was accepted again")
			}

			preview = inspect()
			exec("ALTER TABLE " + table + " MODIFY label VARCHAR(12)")
			expectCode(apply(preview, DraftChange{Row: 0, Column: 2, Text: "Stale"}), "schema_changed")
			labels("Updated", "second")
			preview = inspect()
			driverConfig := mysql.NewConfig()
			driverConfig.Net = "tcp"
			driverConfig.Addr = net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Port))
			driverConfig.User, driverConfig.Passwd, driverConfig.DBName = cfg.User, cfg.Password, cfg.Database
			connector, err := mysql.NewConnector(driverConfig)
			if err != nil {
				t.Fatal(err)
			}
			faultDB := sql.OpenDB(commitFaultConnector{connector})
			c := s.connections[id]
			c.db = faultDB
			defer func() {
				c.db = db
				faultDB.Close()
			}()
			op = apply(preview, DraftChange{Row: 0, Column: 2, Text: "Committed"})
			if op.Error == nil || op.Error.Code != "commit_unknown" || !op.Error.OutcomeUnknown {
				t.Fatalf("expected uncertain commit, got %+v", op.Error)
			}
			labels("Committed", "second")
			if retry := s.StartApply(ApplyRequest{InspectionID: preview, Changes: changes}); retry.Error == nil {
				t.Fatal("unconfirmed preview was accepted again")
			}
		})
	}
}

// Let the real engine commit, then replace its acknowledgement at the driver
// boundary. This exercises the service's uncertainty path without network timing.
type commitFaultConnector struct{ driver.Connector }

func (c commitFaultConnector) Connect(ctx context.Context) (driver.Conn, error) {
	conn, err := c.Connector.Connect(ctx)
	if err != nil {
		return nil, err
	}
	return commitFaultConn{conn}, nil
}

type commitFaultConn struct{ driver.Conn }

func (c commitFaultConn) BeginTx(ctx context.Context, opts driver.TxOptions) (driver.Tx, error) {
	tx, err := c.Conn.(driver.ConnBeginTx).BeginTx(ctx, opts)
	if err != nil {
		return nil, err
	}
	return commitFaultTx{tx}, nil
}

type commitFaultTx struct{ driver.Tx }

func (tx commitFaultTx) Commit() error {
	if err := tx.Tx.Commit(); err != nil {
		return err
	}
	return io.ErrUnexpectedEOF
}
