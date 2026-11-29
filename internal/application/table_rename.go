package application

import (
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/go-sql-driver/mysql"
	"github.com/jackc/pgx/v5"
	values "querylight/internal/database"
)

type RenameTableRequest struct {
	ConnectionID string `json:"connectionID"`
	Schema       string `json:"schema"`
	Table        string `json:"table"`
	NewName      string `json:"newName"`
}

func renameTableSQL(engine string, req RenameTableRequest) CreatePreview {
	if !validTableNames(engine, req.Schema, req.Table, req.NewName) {
		return invalidTableNames()
	}
	if req.NewName == req.Table {
		return CreatePreview{Error: failure("validation", "Enter a different table name.")}
	}
	source := qualifiedTableName(engine, req.Schema, req.Table)
	target := qualifiedTableName(engine, req.Schema, req.NewName)
	if engine == enginePostgres {
		target = pgx.Identifier{req.NewName}.Sanitize()
	}
	return CreatePreview{SQL: "ALTER TABLE " + source + " RENAME TO " + target}
}

func validTableNames(engine string, names ...string) bool {
	for _, name := range names {
		if strings.TrimSpace(name) == "" || !validPreviewColumn(name) ||
			(engine == enginePostgres && len(name) > 63) ||
			(engine != enginePostgres && utf8.RuneCountInString(name) > 64) {
			return false
		}
	}
	return true
}

func invalidTableNames() CreatePreview {
	return CreatePreview{Error: failure("validation", "Enter valid schema and table names within the server identifier limit.")}
}

func quoteTableIdentifier(engine, name string) string {
	if engine == enginePostgres {
		return pgx.Identifier{name}.Sanitize()
	}
	return values.QuoteIdentifier(name)
}

func qualifiedTableName(engine, schema, name string) string {
	return quoteTableIdentifier(engine, schema) + "." + quoteTableIdentifier(engine, name)
}

func (s *Service) PreviewTableRename(req RenameTableRequest) CreatePreview {
	c, fail := s.connection(req.ConnectionID)
	if fail != nil {
		return CreatePreview{Error: fail}
	}
	return renameTableSQL(c.info.Engine, req)
}

func (s *Service) StartTableRename(req RenameTableRequest) ActionReply {
	return s.startTableDDL(req.ConnectionID, func(engine string) CreatePreview { return renameTableSQL(engine, req) }, "Table renamed.", "rename_unknown", "Rename could not be confirmed. Refresh the explorer before retrying.")
}

func (s *Service) startTableDDL(connectionID string, render func(string) CreatePreview, notice, unknownCode, unknownMessage string) ActionReply {
	s.mu.Lock()
	c := s.connections[connectionID]
	if c == nil {
		s.mu.Unlock()
		return ActionReply{Error: failure("disconnected", "Connect again.")}
	}
	preview := render(c.info.Engine)
	if preview.Error != nil {
		s.mu.Unlock()
		return ActionReply{Error: preview.Error}
	}
	op, ctx, fail := s.register(c, "")
	s.mu.Unlock()
	if fail != nil {
		return ActionReply{Error: fail}
	}
	go func() {
		_, err := c.db.ExecContext(ctx, preview.SQL)
		var mysqlError *mysql.MySQLError
		if err != nil && !postgresErrorKeepsSession(err) && !errors.As(err, &mysqlError) {
			outcome := failure(unknownCode, unknownMessage)
			outcome.OutcomeUnknown = true
			err = &applyFailure{outcome}
		}
		s.finish(op, nil, &QueryResult{Notice: notice}, err, ctx)
	}()
	return ActionReply{ID: op.view.ID}
}
