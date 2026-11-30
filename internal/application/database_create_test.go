package application

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"io"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-sql-driver/mysql"
	"github.com/jackc/pgx/v5/pgconn"
)

func TestCreateDatabaseSQL(t *testing.T) {
	for _, tc := range []struct{ engine, name, sql string }{
		{enginePostgres, `qa"db`, `CREATE DATABASE "qa""db"`},
		{engineMySQL, "qa`db", "CREATE DATABASE `qa``db`"},
		{enginePostgres, `qa"; SELECT 1;--`, `CREATE DATABASE "qa""; SELECT 1;--"`},
		{engineMySQL, "qa db", "CREATE DATABASE `qa db`"},
	} {
		preview := createDatabaseSQL(tc.engine, tc.name)
		if preview.Error != nil || preview.SQL != tc.sql {
			t.Fatalf("unsafe/mismatched SQL: %+v", preview)
		}
	}
	for _, engine := range []string{engineMySQL, enginePostgres} {
		for _, name := range []string{"", " ", " leading", "trailing ", "a\x00b", "a\nb", string([]byte{0xff}), strings.Repeat("a", 65)} {
			if createDatabaseSQL(engine, name).Error == nil {
				t.Errorf("accepted invalid name %q for %s", name, engine)
			}
		}
	}
	if createDatabaseSQL(enginePostgres, strings.Repeat("雪", 21)).Error != nil || createDatabaseSQL(enginePostgres, strings.Repeat("雪", 22)).Error == nil {
		t.Fatal("PostgreSQL identifiers must be bounded by bytes")
	}
	if createDatabaseSQL(engineMySQL, strings.Repeat("雪", 64)).Error != nil || createDatabaseSQL(engineMySQL, "a/b").Error == nil || createDatabaseSQL(engineMySQL, "a.b").Error == nil || createDatabaseSQL("unknown", "db").Error == nil {
		t.Fatal("engine identifier restrictions not enforced")
	}
}

type databaseCreateScript struct {
	err       error
	calls     atomic.Int32
	begins    atomic.Int32
	started   chan struct{}
	statement string
	args      []driver.NamedValue
}
type databaseCreateConnector struct{ script *databaseCreateScript }

func (c databaseCreateConnector) Connect(context.Context) (driver.Conn, error) {
	return &databaseCreateConn{c.script}, nil
}
func (c databaseCreateConnector) Driver() driver.Driver { return databaseCreateDriver{} }

type databaseCreateDriver struct{}

func (databaseCreateDriver) Open(string) (driver.Conn, error) {
	return nil, errors.New("connector only")
}

type databaseCreateConn struct{ script *databaseCreateScript }

func (c *databaseCreateConn) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("unexpected prepare")
}
func (c *databaseCreateConn) Close() error { return nil }
func (c *databaseCreateConn) Begin() (driver.Tx, error) {
	c.script.begins.Add(1)
	return nil, errors.New("CREATE DATABASE must not begin a transaction")
}
func (c *databaseCreateConn) ExecContext(ctx context.Context, text string, args []driver.NamedValue) (driver.Result, error) {
	c.script.calls.Add(1)
	c.script.statement = text
	if c.script.started != nil {
		close(c.script.started)
		<-ctx.Done()
		return nil, ctx.Err()
	}
	return driver.RowsAffected(0), c.script.err
}
func (c *databaseCreateConn) QueryContext(_ context.Context, text string, args []driver.NamedValue) (driver.Rows, error) {
	c.script.statement = text
	c.script.args = args
	return &databaseCountRow{}, nil
}

type databaseCountRow struct{ done bool }

func (*databaseCountRow) Columns() []string { return []string{"count"} }
func (*databaseCountRow) Close() error      { return nil }
func (r *databaseCountRow) Next(values []driver.Value) error {
	if r.done {
		return io.EOF
	}
	r.done = true
	values[0] = int64(1)
	return nil
}

func databaseScriptService(engine string, script *databaseCreateScript) *Service {
	s := NewService(context.Background())
	s.connections["fixture"] = &connection{info: ConnectionInfo{ID: "fixture", Engine: engine}, db: sql.OpenDB(databaseCreateConnector{script}), ctx: s.ctx, cancel: func() {}}
	return s
}
func waitDatabaseOperation(t *testing.T, s *Service, id string) OperationView {
	t.Helper()
	until := time.Now().Add(3 * time.Second)
	for time.Now().Before(until) {
		op := s.GetOperation(id)
		if op.Status != "running" {
			return op
		}
		time.Sleep(time.Millisecond)
	}
	s.CancelOperation(id)
	t.Fatal("database creation did not settle")
	return OperationView{}
}

func TestDatabaseCreationConfirmationAndSingleAttempt(t *testing.T) {
	for _, tc := range []struct {
		name, engine, code string
		err                error
		unknown            bool
	}{
		{"success", enginePostgres, "", nil, false},
		{"pg duplicate", enginePostgres, "exists", &pgconn.PgError{Code: "42P04", Severity: "ERROR"}, false},
		{"pg permission", enginePostgres, "permission", &pgconn.PgError{Code: "42501", Severity: "ERROR"}, false},
		{"mysql duplicate", engineMySQL, "exists", &mysql.MySQLError{Number: 1007}, false},
		{"mysql permission", engineMySQL, "permission", &mysql.MySQLError{Number: 1044}, false},
		{"lost response", enginePostgres, "database_create_unknown", io.ErrUnexpectedEOF, true},
		{"bad connection", engineMySQL, "database_create_unknown", driver.ErrBadConn, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			script := &databaseCreateScript{err: tc.err}
			s := databaseScriptService(tc.engine, script)
			defer s.Shutdown()
			req := CreateDatabaseRequest{ConnectionID: "fixture", Name: "reviewed_database"}
			preview := s.PreviewCreateDatabase(req)
			if preview.Error != nil || script.calls.Load() != 0 {
				t.Fatal("preview must not execute")
			}
			if reply := s.StartCreateDatabase(req); reply.Error == nil || reply.Error.Code != "confirmation" {
				t.Fatal("creation without exact confirmation accepted")
			}
			req.Confirmation = req.Name
			start := s.StartCreateDatabase(req)
			if start.Error != nil {
				t.Fatal(start.Error)
			}
			op := waitDatabaseOperation(t, s, start.ID)
			if tc.code == "" {
				if op.Error != nil || op.Status != "succeeded" {
					t.Fatal(op.Error)
				}
			} else if op.Error == nil || op.Error.Code != tc.code || op.Error.OutcomeUnknown != tc.unknown {
				t.Fatalf("wrong creation outcome: %+v", op.Error)
			}
			if script.calls.Load() != 1 || script.begins.Load() != 0 || script.statement != preview.SQL {
				t.Fatal("execution retried, opened a transaction, or differed from review")
			}
		})
	}
}

func TestCancelledDatabaseCreationRequiresInspection(t *testing.T) {
	script := &databaseCreateScript{started: make(chan struct{})}
	s := databaseScriptService(enginePostgres, script)
	defer s.Shutdown()
	start := s.StartCreateDatabase(CreateDatabaseRequest{ConnectionID: "fixture", Name: "cancelled", Confirmation: "cancelled"})
	if start.Error != nil {
		t.Fatal(start.Error)
	}
	select {
	case <-script.started:
	case <-time.After(time.Second):
		t.Fatal("execution never started")
	}
	s.CancelOperation(start.ID)
	op := waitDatabaseOperation(t, s, start.ID)
	if op.Error == nil || !op.Error.OutcomeUnknown || op.Error.Code != "database_create_unknown" || script.calls.Load() != 1 {
		t.Fatal("cancellation must not claim the database was not created")
	}
}

func TestCheckDatabaseBindsName(t *testing.T) {
	for _, engine := range []string{engineMySQL, enginePostgres} {
		script := &databaseCreateScript{}
		s := databaseScriptService(engine, script)
		name := "check'quoted"
		result := s.CheckDatabase(CreateDatabaseRequest{ConnectionID: "fixture", Name: name})
		argumentCount := 2
		if engine == enginePostgres {
			argumentCount = 1
		}
		if result.Error != nil || !result.Exists || len(script.args) != argumentCount || script.args[0].Value != name || strings.Contains(script.statement, name) || script.calls.Load() != 0 {
			t.Fatal("existence check must bind the name without executing DDL")
		}
		s.Shutdown()
	}
}
