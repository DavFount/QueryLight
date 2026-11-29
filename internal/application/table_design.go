package application

import (
	"context"
	"database/sql"
	"strings"
	"time"
	"unicode/utf8"
)

type TableDesignRequest struct {
	mysqlDefinition string
	ConnectionID    string       `json:"connectionID"`
	Schema          string       `json:"schema"`
	Table           string       `json:"table"`
	Action          string       `json:"action"`
	Column          CreateColumn `json:"column"`
	Existing        string       `json:"existing"`
	Confirmation    string       `json:"confirmation"`
}

func designTableSQL(engine string, req TableDesignRequest) CreatePreview {
	if !validTableNames(engine, req.Schema, req.Table) {
		return invalidTableNames()
	}
	invalid := CreatePreview{Error: failure("validation", "Choose a valid column or index name.")}
	name := func(s string) string { return quoteTableIdentifier(engine, s) }
	table := qualifiedTableName(engine, req.Schema, req.Table)
	prefix := "ALTER TABLE " + table + " "
	switch req.Action {
	case "add":
		if req.Column.PrimaryKey {
			return CreatePreview{Error: failure("validation", "Add the column before assigning a primary key.")}
		}
		// Use the create form's column validation and literal handling.
		rendered := renderObjectSQL(engine, CreateObjectRequest{Schema: req.Schema, Table: req.Table, Columns: []CreateColumn{req.Column}}, true)
		if rendered.Error != nil {
			return rendered
		}
		return CreatePreview{SQL: prefix + "ADD COLUMN " + rendered.SQL}
	case "type", "nullable", "required":
		if !validTableNames(engine, req.Existing) {
			return invalid
		}
		if engine != enginePostgres {
			if req.mysqlDefinition == "" {
				return invalid
			}
			return CreatePreview{SQL: prefix + "MODIFY COLUMN " + name(req.Existing) + " " + req.mysqlDefinition}
		}
		alter := prefix + "ALTER COLUMN " + name(req.Existing)
		if req.Action == "nullable" {
			return CreatePreview{SQL: alter + " DROP NOT NULL"}
		}
		if req.Action == "required" {
			return CreatePreview{SQL: alter + " SET NOT NULL"}
		}
		typ := req.Column.catalogType
		if typ == "" && validCreateType(engine, req.Column.Type) {
			typ = req.Column.Type
		}
		if typ == "" {
			return CreatePreview{Error: failure("validation", "Choose a supported column type.")}
		}
		return CreatePreview{SQL: alter + " TYPE " + typ}
	case "set_default", "drop_default":
		if !validTableNames(engine, req.Existing) {
			return invalid
		}
		alter := prefix + "ALTER COLUMN " + name(req.Existing)
		if req.Action == "drop_default" {
			return CreatePreview{SQL: alter + " DROP DEFAULT"}
		}
		value := req.Column.DefaultValue
		if len(value) > 1024 || !utf8.ValidString(value) || strings.ContainsRune(value, 0) {
			return CreatePreview{Error: failure("validation", "Enter a valid default literal up to 1 KiB.")}
		}
		return CreatePreview{SQL: alter + " SET DEFAULT " + defaultLiteral(engine, value)}

	case "rename":
		if !validTableNames(engine, req.Existing, req.Column.Name) || req.Existing == req.Column.Name {
			return invalid
		}
		return CreatePreview{SQL: prefix + "RENAME COLUMN " + name(req.Existing) + " TO " + name(req.Column.Name)}
	case "drop":
		if !validTableNames(engine, req.Existing) {
			return invalid
		}
		statement := prefix + "DROP COLUMN " + name(req.Existing)
		if engine == enginePostgres {
			statement += " RESTRICT"
		}
		return CreatePreview{SQL: statement}
	case "index", "unique", "primary":
		if !validTableNames(engine, req.Existing) {
			return invalid
		}
		if req.Action == "primary" {
			return CreatePreview{SQL: prefix + "ADD PRIMARY KEY (" + name(req.Existing) + ")"}
		}
		if !validTableNames(engine, req.Column.Name) {
			return invalid
		}
		kind := "CREATE INDEX "
		if req.Action == "unique" {
			kind = "CREATE UNIQUE INDEX "
		}
		return CreatePreview{SQL: kind + name(req.Column.Name) + " ON " + table + " (" + name(req.Existing) + ")"}
	default:
		return CreatePreview{Error: failure("validation", "Choose a supported table change.")}
	}
}

func (s *Service) prepareTableDesign(req TableDesignRequest) (TableDesignRequest, *Failure) {
	c, fail := s.connection(req.ConnectionID)
	if fail != nil {
		return req, fail
	}
	if req.Action == "add" || req.Action == "type" {
		columns, fail := s.resolveColumnTypes(req.ConnectionID, []CreateColumn{req.Column})
		if fail != nil {
			return req, fail
		}
		req.Column = columns[0]
	}
	if c.info.Engine == enginePostgres || req.Action != "type" && req.Action != "nullable" && req.Action != "required" {
		return req, nil
	}
	ctx, cancel := context.WithTimeout(c.ctx, 5*time.Second)
	defer cancel()
	var typ, nullable, extra, comment string
	var defaultValue, charset, collation sql.NullString
	err := c.db.QueryRowContext(ctx, `SELECT COLUMN_TYPE,IS_NULLABLE,EXTRA,COLUMN_COMMENT,COLUMN_DEFAULT,CHARACTER_SET_NAME,COLLATION_NAME
  FROM information_schema.COLUMNS WHERE BINARY TABLE_SCHEMA=BINARY ? AND BINARY TABLE_NAME=BINARY ? AND BINARY COLUMN_NAME=BINARY ?`,
		req.Schema, req.Table, req.Existing).Scan(&typ, &nullable, &extra, &comment, &defaultValue, &charset, &collation)
	if err != nil {
		return req, safeError(err)
	}
	if extra != "" || comment != "" || defaultValue.Valid && !strings.EqualFold(defaultValue.String, "NULL") {
		return req, failure("column_attributes", "This column has attributes that require an explicit SQL migration to preserve.")
	}
	if req.Action == "type" {
		typ = req.Column.Type
	}
	if !validCreateType(c.info.Engine, typ) {
		return req, failure("validation", "Choose a supported column type.")
	}
	if charset.Valid {
		// Keep the source charset and collation on text-to-text changes. Refuse
		// automatic changes between character and non-character families.
		lower := strings.ToLower(typ)
		if !strings.Contains(lower, "char") && !strings.HasSuffix(lower, "text") && !strings.HasPrefix(lower, "enum(") && !strings.HasPrefix(lower, "set(") {
			return req, failure("column_attributes", "Use an explicit SQL migration to change the column's character set or type family.")
		}
		if !validTableNames(c.info.Engine, charset.String, collation.String) {
			return req, invalidTableNames().Error
		}
		typ += " CHARACTER SET " + quoteTableIdentifier(c.info.Engine, charset.String) + " COLLATE " + quoteTableIdentifier(c.info.Engine, collation.String)
	}
	req.mysqlDefinition = typ + " NOT NULL"
	if req.Action == "nullable" || req.Action != "required" && nullable == "YES" {
		req.mysqlDefinition = typ + " NULL"
	}
	return req, nil
}

func (s *Service) PreviewTableDesign(req TableDesignRequest) CreatePreview {
	c, fail := s.connection(req.ConnectionID)
	if fail != nil {
		return CreatePreview{Error: fail}
	}
	req, fail = s.prepareTableDesign(req)
	if fail != nil {
		return CreatePreview{Error: fail}
	}
	return designTableSQL(c.info.Engine, req)
}

func (s *Service) StartTableDesign(req TableDesignRequest) ActionReply {
	if req.Action == "drop" && req.Confirmation != req.Existing {
		return ActionReply{Error: failure("validation", "Type the exact column name to confirm deletion.")}
	}
	req, fail := s.prepareTableDesign(req)
	if fail != nil {
		return ActionReply{Error: fail}
	}
	return s.startTableDDL(req.ConnectionID, func(engine string) CreatePreview { return designTableSQL(engine, req) },
		"Table definition updated.", "table_design_unknown", "The change could not be confirmed. Refresh the table before trying again.")
}
