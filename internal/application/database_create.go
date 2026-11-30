package application

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/go-sql-driver/mysql"
	"github.com/jackc/pgx/v5/pgconn"
)

type CreateDatabaseRequest struct {
	ConnectionID string `json:"connectionID"`
	Name         string `json:"name"`
	Confirmation string `json:"confirmation"`
}

type DatabaseStatus struct {
	Exists bool     `json:"exists"`
	Error  *Failure `json:"error"`
}

func createDatabaseSQL(engine, name string) CreatePreview {
	if engine != engineMySQL && engine != enginePostgres {
		return CreatePreview{Error: failure("validation", "Choose a supported database engine.")}
	}
	valid := utf8.ValidString(name) && strings.TrimSpace(name) == name && name != "" && !strings.ContainsFunc(name, unicode.IsControl)
	if engine == enginePostgres {
		valid = valid && len(name) <= 63
	} else {
		valid = valid && len(name) <= 256 && utf8.RuneCountInString(name) <= 64 && !strings.ContainsAny(name, "./\\")
	}
	if !valid {
		return CreatePreview{Error: failure("validation", "Enter a database name within the server identifier limit, without surrounding whitespace, control characters, or unsupported filename characters.")}
	}
	// No IF NOT EXISTS/OR REPLACE: an existing database is an explicit error.
	return CreatePreview{SQL: "CREATE DATABASE " + quoteTableIdentifier(engine, name)}
}

func (s *Service) PreviewCreateDatabase(req CreateDatabaseRequest) CreatePreview {
	c, fail := s.connection(req.ConnectionID)
	if fail != nil {
		return CreatePreview{Error: fail}
	}
	return createDatabaseSQL(c.info.Engine, req.Name)
}

// Checking visibility is inspection, not proof that this operation created it.
func (s *Service) CheckDatabase(req CreateDatabaseRequest) DatabaseStatus {
	c, fail := s.connection(req.ConnectionID)
	if fail != nil {
		return DatabaseStatus{Error: fail}
	}
	if preview := createDatabaseSQL(c.info.Engine, req.Name); preview.Error != nil {
		return DatabaseStatus{Error: preview.Error}
	}
	ctx, cancel := context.WithTimeout(c.ctx, 10*time.Second)
	defer cancel()
	// Follow server identifier case rules without accent-folding a different
	// database name through information_schema's display collation.
	statement := "SELECT count(*) FROM information_schema.SCHEMATA WHERE BINARY IF(@@lower_case_table_names=0,SCHEMA_NAME,LOWER(SCHEMA_NAME)) = BINARY IF(@@lower_case_table_names=0,?,LOWER(?))"
	args := []any{req.Name, req.Name}
	if c.info.Engine == enginePostgres {
		statement = "SELECT count(*) FROM pg_catalog.pg_database WHERE datname=$1"
		args = []any{req.Name}
	}
	var count int
	if err := c.db.QueryRowContext(ctx, statement, args...).Scan(&count); err != nil {
		return DatabaseStatus{Error: safeError(err)}
	}
	return DatabaseStatus{Exists: count > 0}
}

func databaseCreationFailure(err error, engine string) *Failure {
	var pg *pgconn.PgError
	var my *mysql.MySQLError
	if errors.As(err, &pg) {
		if pg.Code == "42P04" {
			return failure("exists", "A database with this name already exists. Choose another name.")
		}
		if pg.Code == "42501" {
			return failure("permission", "Creating a PostgreSQL database requires CREATEDB or superuser rights. Connect with an authorized account.")
		}
		if postgresErrorKeepsSession(err) {
			return safeError(err)
		}
	}
	if errors.As(err, &my) {
		if my.Number == 1007 {
			return failure("exists", "A database with this name already exists. Choose another name.")
		}
		if engine == engineMySQL && (my.Number == 1044 || my.Number == 1142 || my.Number == 1227) {
			return failure("permission", "This account needs CREATE permission for the target database. Connect with an authorized account.")
		}
		return safeError(err)
	}
	return &Failure{Code: "database_create_unknown", Message: "Database creation could not be confirmed. Check whether the database exists and inspect the server before another attempt. The request was not retried.", OutcomeUnknown: true}
}

func (s *Service) StartCreateDatabase(req CreateDatabaseRequest) ActionReply {
	s.mu.Lock()
	c := s.connections[req.ConnectionID]
	if c == nil {
		s.mu.Unlock()
		return ActionReply{Error: failure("disconnected", "Connect again.")}
	}
	preview := createDatabaseSQL(c.info.Engine, req.Name)
	if preview.Error != nil {
		s.mu.Unlock()
		return ActionReply{Error: preview.Error}
	}
	if req.Confirmation != req.Name {
		s.mu.Unlock()
		return ActionReply{Error: failure("confirmation", "Type the database name exactly before creating it.")}
	}
	op, ctx, fail := s.register(c, "")
	s.mu.Unlock()
	if fail != nil {
		return ActionReply{Error: fail}
	}
	go func() {
		start := time.Now()
		var result *QueryResult
		// A dedicated non-editor connection keeps CREATE DATABASE outside any
		// explicit user transaction. Conn.ExecContext also avoids DB.Exec retries.
		conn, err := c.db.Conn(ctx)
		if err == nil {
			defer discardConnection(conn)
			_, err = conn.ExecContext(ctx, preview.SQL)
			if err != nil {
				err = &applyFailure{databaseCreationFailure(err, c.info.Engine)}
			} else {
				result = &QueryResult{Columns: []Column{}, Rows: [][]Cell{}, Notice: "Database created using server defaults.", ElapsedMS: time.Since(start).Milliseconds()}
			}
		}
		s.finish(op, nil, result, err, ctx)
	}()
	return ActionReply{ID: op.view.ID}
}
