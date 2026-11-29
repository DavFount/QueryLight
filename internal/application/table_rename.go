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
	for _, name := range []string{req.Schema, req.Table, req.NewName} {
		if strings.TrimSpace(name) == "" || !validPreviewColumn(name) ||
			(engine == enginePostgres && len(name) > 63) ||
			(engine != enginePostgres && utf8.RuneCountInString(name) > 64) {
			return CreatePreview{Error: failure("validation", "Enter valid schema and table names within the server identifier limit.")}
		}
	}
	if req.NewName == req.Table {
		return CreatePreview{Error: failure("validation", "Enter a different table name.")}
	}
	if engine == enginePostgres {
		return CreatePreview{SQL: "ALTER TABLE " + pgx.Identifier{req.Schema, req.Table}.Sanitize() +
			" RENAME TO " + pgx.Identifier{req.NewName}.Sanitize()}
	}
	table := func(name string) string {
		return values.QuoteIdentifier(req.Schema) + "." + values.QuoteIdentifier(name)
	}
	return CreatePreview{SQL: "ALTER TABLE " + table(req.Table) + " RENAME TO " + table(req.NewName)}
}

func (s *Service) PreviewTableRename(req RenameTableRequest) CreatePreview {
	c, fail := s.connection(req.ConnectionID)
	if fail != nil {
		return CreatePreview{Error: fail}
	}
	return renameTableSQL(c.info.Engine, req)
}

func (s *Service) StartTableRename(req RenameTableRequest) ActionReply {
	s.mu.Lock()
	c := s.connections[req.ConnectionID]
	if c == nil {
		s.mu.Unlock()
		return ActionReply{Error: failure("disconnected", "Connect again.")}
	}
	preview := renameTableSQL(c.info.Engine, req)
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
			outcome := failure("rename_unknown", "Rename could not be confirmed. Refresh the explorer before retrying.")
			outcome.OutcomeUnknown = true
			err = &applyFailure{outcome}
		}
		s.finish(op, nil, &QueryResult{Notice: "Table renamed."}, err, ctx)
	}()
	return ActionReply{ID: op.view.ID}
}
